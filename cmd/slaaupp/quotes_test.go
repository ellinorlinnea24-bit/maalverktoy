package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sitatprøve set inn ei snøgg ordbok og ei sitatkjelda som ikkje svarar
// fyrr slepp er lati att. Ho hev berre sitat til grunnformi «gvelv».
func sitatprøve(t *testing.T, slepp <-chan struct{}) {
	eigiVakt(t, time.Minute, time.Minute)
	t.Setenv("SLAAUPP_ISLEX", "/finst/ikkje")
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	uppslag := func(maal, kjelda, ord string) *Uppslag {
		return nyttUppslag(maal, kjelda, ord, klasseNamnord, 1)
	}
	kjeldor = []kjelde{
		{namn: "ordbank", tittel: "Ordbank", nett: true, sok: func(
			_ context.Context, ord string) (Svar, error) {
			u := uppslag("nynorsk", "ordbank", "gvelv")
			u.leggTyding("ting av tre")
			return Svar{Grunnformer: []string{"gvelv"},
				Bolkar:  []Bolk{{Yverskrift: "gvelv"}},
				Uppslag: []Uppslag{*u}}, nil
		}},
		{namn: "sitatboki", tittel: "Sitatboki", nett: true,
			attpaa: true, frist: time.Minute, sok: func(
				ctx context.Context, ord string) (Svar, error) {
				select {
				case <-slepp:
				case <-ctx.Done():
					return Svar{}, ctx.Err()
				}
				if ord != "gvelv" {
					return Svar{}, nil
				}
				u := uppslag("nynorsk", "sitatboki", ord)
				u.leggSitat(Sitat{Maal: "nynorsk",
					Tekst: "Kvar gvelv hev sitt lok."})
				return Svar{Bolkar: []Bolk{{Yverskrift: ord}},
					Uppslag: []Uppslag{*u}}, nil
			}},
	}
}

// strøym køyrer den rette tenaren og gjev hendingane etter kvart.
func strøym(t *testing.T, sti string) <-chan [2]string {
	mux, err := vegar("", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	res, err := http.Get(s.URL + sti)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	ut := make(chan [2]string, 100)
	go func() {
		defer close(ut)
		les := bufio.NewScanner(res.Body)
		les.Buffer(nil, 1<<22)
		var slag string
		for les.Scan() {
			namn, verd, _ := strings.Cut(les.Text(), ": ")
			switch namn {
			case "event":
				slag = verd
			case "data":
				ut <- [2]string{slag, verd}
			}
		}
	}()
	return ut
}

func fram(t *testing.T, straum <-chan [2]string, slag string) string {
	t.Helper()
	ut := time.After(romsleg)
	for {
		select {
		case h, ok := <-straum:
			if !ok {
				t.Fatal("straumen slutta fyre " + slag)
			}
			if h[0] == slag {
				var html string
				err := json.Unmarshal([]byte(h[1]), &html)
				if err != nil {
					t.Fatal(err)
				}
				return html
			}
		case <-ut:
			t.Fatal("kom aldri: " + slag)
		}
	}
}

// Sida kjem medan sitatkjelda framleis tenkjer, og sitatet til grunnformi
// kjem etterpaa.
func TestSidaVentarIkkjePaaSitati(t *testing.T) {
	slepp := make(chan struct{})
	sitatprøve(t, slepp)
	straum := strøym(t, "/strom?ord=gvelvi")

	fyrst := fram(t, straum, "ferdig")
	if !strings.Contains(fyrst, "ting av tre") ||
		!strings.Contains(fyrst, "data-pending") ||
		strings.Contains(fyrst, "sitt lok") {
		t.Errorf("fyrste sida: %s", fyrst)
	}
	close(slepp)
	sist := fram(t, straum, "quotes")
	if !strings.Contains(sist, "sitt lok") ||
		!strings.Contains(sist, "ting av tre") ||
		strings.Contains(sist, "data-pending") {
		t.Errorf("siste sida: %s", sist)
	}
	_, alt, _ := strings.Cut(sist, `<div class="alt"`)
	if i, j := strings.Index(alt, "Ordbank"),
		strings.Index(alt, "Sitatboki"); i < 0 || j < i {
		t.Errorf("kjeldone stend ikkje i rekkja: %d %d", i, j)
	}
	if _, ok := <-straum; ok {
		t.Error("det kom noko etter sitati")
	}
}

// Lesaren fær det same i tvo svar.
func TestSogaOgQuotes(t *testing.T) {
	slepp := make(chan struct{})
	sitatprøve(t, slepp)
	spyr := func(veg http.HandlerFunc, sti string) (ut SogaSvar) {
		w := httptest.NewRecorder()
		veg(w, httptest.NewRequest("GET", sti, nil))
		if err := json.Unmarshal(w.Body.Bytes(), &ut); err != nil {
			t.Fatal(err)
		}
		return ut
	}
	byrja := time.Now()
	s := spyr(sogaVeg(time.Minute), "/soga?quotes=0&ord=gvelvi")
	if tok := time.Since(byrja); tok > romsleg || len(s.Sitat) != 0 ||
		len(s.Matriser) == 0 || len(s.Late) != 0 {
		t.Errorf("/soga tok %v: %+v", tok, s)
	}
	close(slepp)
	// Den fyrste umgangen gjev grunnformi, den andre sitatet.
	q := spyr(quotesVeg(time.Minute), "/quotes?ord=gvelvi")
	if len(q.Sitat) != 1 || q.Sitat[0].Tekst !=
		"Kvar gvelv hev sitt lok." || len(q.Late) != 0 {
		t.Errorf("/quotes: %+v", q)
	}
}

// Gjeng lesaren sin veg, skal straumen slutta, og ingen skriva til han.
func TestStraumenSluttarMedLesaren(t *testing.T) {
	sitatprøve(t, make(chan struct{}))
	mux, err := vegar("", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ferdig := make(chan struct{})
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
		close(ferdig)
	}))
	s.Start()
	t.Cleanup(s.Close)
	c, err := net.Dial("tcp", s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte("GET /strom?ord=gvelvi HTTP/1.1\r\nHost: x\r\n\r\n"))
	c.Read(make([]byte, 64))
	c.Close()
	select {
	case <-ferdig:
	case <-time.After(romsleg):
		t.Error("straumen heng att")
	}
}
