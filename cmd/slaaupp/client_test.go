package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// islexSom gjev ISLEX med ein tenar som er burte paa ein viss maate. Etter
// prøva vert sambandet slept, og hentingi i bakgrunnen fær gjera seg ferdig.
func islexSom(t *testing.T, kopla koplar) kjelde {
	eigenBuffer(t)
	t.Setenv("SLAAUPP_ISLEX", "/finst/ikkje")
	adr, klient := islexAPI, islexKlient
	t.Cleanup(func() { islexAPI, islexKlient = adr, klient })
	slepp := make(chan struct{})
	islexAPI = "http://islex.invalid/"
	islexKlient = klientMed(func(ctx context.Context, nett,
		adr string) (net.Conn, error) {
		ctx, stogg := context.WithCancel(ctx)
		go func() { <-slepp; stogg() }()
		return kopla(ctx, nett, adr)
	})
	k := kjeldaMed(t, "islex")
	sok := k.sok
	// Éin gong: vert ho spurd att i andre umgangen, ryk prøva her.
	var ute sync.WaitGroup
	ute.Add(1)
	k.sok = func(ctx context.Context, ord string) (Svar, error) {
		defer ute.Done()
		return sok(ctx, ord)
	}
	t.Cleanup(func() { close(slepp); ute.Wait() })
	return k
}

// kastar er eit nett som kastar pakkone: ingen svarar, og freistnaden
// gjeng ut etter tid.
func kastar(tid time.Duration) koplar {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		select {
		case <-time.After(tid):
			return nil, &net.OpError{Op: "dial",
				Err: os.ErrDeadlineExceeded}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// tegjande tek imot sambandet og segjer aldri eit ord.
func tegjande() koplar {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		vaar, deira := net.Pipe()
		context.AfterFunc(ctx, func() { deira.Close() })
		go func() {
			b := make([]byte, 1024)
			for {
				if _, err := deira.Read(b); err != nil {
					return
				}
			}
		}()
		return vaar, nil
	}
}

func kjeldaMed(t *testing.T, namn string) kjelde {
	t.Helper()
	i := slices.IndexFunc(kjeldor, func(k kjelde) bool {
		return k.namn == namn
	})
	if i < 0 {
		t.Fatal("inga kjelda heiter " + namn)
	}
	return kjeldor[i]
}

// «husi» stend ikkje i Ordbokene. Det finst fyrst i andre umgangen, under
// «hus», og den skal faa tid endaa um ISLEX heng.
func TestHusiNaarISLEXHeng(t *testing.T) {
	const frist = 2 * time.Second
	for namn, kopla := range map[string]koplar{
		"ikkje samband": kastar(stutt),
		"kastar alt":    kastar(time.Hour),
		"tegjer":        tegjande(),
	} {
		t.Run(namn, func(t *testing.T) {
			eigiVakt(t, time.Minute, time.Minute)
			islex := islexSom(t, kopla)
			ordbokapiProve(t, map[string]string{"hus": artikkel("1",
				"Substantiv", "gvelv med dør", "hus")})
			gamle := kjeldor
			valde := []kjelde{
				{namn: "ordbank", sok: func(context.Context,
					string) (Svar, error) {
					hus := []string{"hus"}
					return Svar{Grunnformer: hus}, nil
				}},
				kjeldaMed(t, "ordbokapi"), islex,
			}
			kjeldor = valde
			defer func() { kjeldor = gamle }()

			w := httptest.NewRecorder()
			byrja := time.Now()
			tydingVeg(time.Minute)(w, httptest.NewRequest("GET",
				"/tyding?ord=husi&frist=2000", nil))
			if tok := time.Since(byrja); tok > frist {
				t.Errorf("tok %v", tok)
			}
			var ut TydingSvar
			err := json.Unmarshal(w.Body.Bytes(), &ut)
			if err != nil {
				t.Fatal(err)
			}
			if len(ut.Kjelder) != 1 ||
				ut.Kjelder[0].Kjelde != "ordbokapi" ||
				ut.Kjelder[0].Uppslag[0].Lemma != "hus" {
				t.Errorf("Ordbokene kom ikkje med: %+v", ut)
			}
			if !slices.Equal(ut.Late, []string{"islex"}) {
				t.Errorf("late: %v", ut.Late)
			}
			kviler, _ := vakt.kviler("islex")
			if kviler != (namn == "ikkje samband") {
				t.Errorf("kviler: %v", kviler)
			}
		})
	}
}

// Eit samband som vert avvist med ein gong, held ingen att.
func TestAvvistKjeldaKvilerIkkje(t *testing.T) {
	v := &nettvakt{hent: time.Minute, kvil: time.Minute}
	s := httptest.NewServer(http.NotFoundHandler())
	s.Close()
	k := nettklient()
	_, err := spyrNett(context.Background(), v, "x", romsleg,
		func(ctx context.Context) (int, error) {
			r, _ := http.NewRequestWithContext(ctx, "GET",
				s.URL, nil)
			_, err := k.Do(r)
			return 0, err
		})
	if kviler, _ := v.kviler("x"); err == nil || erSein(err) || kviler {
		t.Errorf("feil %v, kviler %v", err, kviler)
	}
}
