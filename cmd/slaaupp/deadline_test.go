package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

const (
	stutt = 30 * time.Millisecond
	// romsleg er grensa for «ho heldt ikkje dei hine att», med god mon
	// for ei maskin som hev mykje aa gjera.
	romsleg = 2 * time.Second
)

// heng er ei kjelda som aldri svarar, og som ikkje bryr seg um ctx.
func heng(t *testing.T) func(context.Context, string) (Svar, error) {
	slepp := make(chan struct{})
	t.Cleanup(func() { close(slepp) })
	return func(context.Context, string) (Svar, error) {
		<-slepp
		return Svar{}, nil
	}
}

// eigiVakt gjev prøva si eigi vakt, so ho ikkje arvar kvilande kjeldor.
func eigiVakt(t *testing.T, hent, kvil time.Duration) {
	gamal := vakt
	vakt = &nettvakt{hent: hent, kvil: kvil}
	t.Cleanup(func() { vakt = gamal })
}

func ventPaa(t *testing.T, kva string, sant func() bool) {
	t.Helper()
	for slutt := time.Now().Add(romsleg); !sant(); {
		if time.Now().After(slutt) {
			t.Fatal("kom aldri: " + kva)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDaudKjeldaHeldIngenAtt(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	var spurde atomic.Int32
	valde := []kjelde{
		{namn: "daud", nett: true, frist: stutt, sok: heng(t)},
		{namn: "ordbank", sok: func(_ context.Context,
			ord string) (Svar, error) {
			return Svar{Grunnformer: []string{"gvelv"},
				Bolkar: []Bolk{{Yverskrift: ord}}}, nil
		}},
		{namn: "kvikk", nett: true, sok: func(ctx context.Context,
			ord string) (Svar, error) {
			spurde.Add(1)
			if ctx.Err() != nil || ord != "gvelv" {
				return Svar{}, ctx.Err()
			}
			return Svar{Bolkar: []Bolk{{Yverskrift: ord}}}, nil
		}},
	}
	byrja := time.Now()
	ctx, stogg := context.WithTimeout(context.Background(), time.Minute)
	defer stogg()
	svar := spyrAlle(ctx, valde, "gvelvane")
	andreUmgangen(ctx, valde, svar, "gvelvane", nil)
	if tok := time.Since(byrja); tok > romsleg {
		t.Errorf("den daude heldt dei hine att i %v", tok)
	}
	if !svar[0].Sein || svar[0].Feil == "" {
		t.Errorf("den daude melde ikkje fraa: %+v", svar[0])
	}
	if len(svar[2].Bolkar) != 1 || spurde.Load() != 2 {
		t.Errorf("andre umgangen fekk ikkje tid: %+v", svar[2])
	}
	if s := seine(svar); !slices.Equal(s, []string{"daud"}) {
		t.Errorf("seine: %v", s)
	}
}

func TestTregHentingGjengVidare(t *testing.T) {
	v := &nettvakt{hent: time.Minute, kvil: time.Minute}
	slepp, ferdig := make(chan struct{}), make(chan error, 1)
	ctx, stogg := context.WithCancel(context.Background())
	_, err := spyrNett(ctx, v, "treg", stutt,
		func(inne context.Context) (int, error) {
			<-slepp
			ferdig <- inne.Err()
			return 1, nil
		})
	if !erSein(err) {
		t.Fatalf("vilde ha ei sein kjelda, fekk %v", err)
	}
	stogg() // uppslaget er ferdigt
	close(slepp)
	if err := <-ferdig; err != nil {
		t.Errorf("hentingi vart broti av: %v", err)
	}
	if kviler, _ := v.kviler("treg"); kviler {
		t.Error("ei treg kjelda som svarar, skal ikkje kvila")
	}
}

func TestLesarenGjengSinVeg(t *testing.T) {
	v := &nettvakt{hent: time.Minute, kvil: time.Minute}
	ctx, stogg := context.WithCancel(context.Background())
	inni, ferdig := make(chan struct{}), make(chan error, 1)
	go func() { <-inni; stogg() }()
	_, err := spyrNett(ctx, v, "x", time.Minute,
		func(inne context.Context) (int, error) {
			close(inni)
			<-inne.Done()
			ferdig <- inne.Err()
			return 0, inne.Err()
		})
	if erSein(err) || err == nil {
		t.Errorf("eit avbrot skal ikkje heita sein: %v", err)
	}
	if err := <-ferdig; err != context.Canceled {
		t.Errorf("hentingi heldt fram: %v", err)
	}
	if kviler, _ := v.kviler("x"); kviler {
		t.Error("kjelda skal ikkje kvila for det")
	}
}

func TestDaudKjeldaKvilerOgKjemAtt(t *testing.T) {
	v := &nettvakt{hent: stutt, kvil: time.Hour}
	var spurd atomic.Int32
	var lever atomic.Bool
	spyr := func() (int, error) {
		return spyrNett(context.Background(), v, "x", stutt,
			func(ctx context.Context) (int, error) {
				spurd.Add(1)
				if lever.Load() {
					return 7, nil
				}
				<-ctx.Done()
				return 0, ctx.Err()
			})
	}
	spyr()
	ventPaa(t, "kvila", func() bool {
		k, _ := v.kviler("x")
		return k
	})
	for range 5 {
		if _, err := spyr(); !erSein(err) {
			t.Fatalf("kvilande kjelda gav %v", err)
		}
	}
	if n := spurd.Load(); n != 1 {
		t.Fatalf("ei kvilande kjelda vart spurd %d gonger", n)
	}

	// Kvila er yver, og kjelda lever att.
	lever.Store(true)
	v.laas.Lock()
	v.neste["x"] = time.Now().Add(-time.Second)
	v.laas.Unlock()
	if _, err := spyr(); !erSein(err) {
		t.Fatalf("prøva skal gaa i bakgrunnen, fekk %v", err)
	}
	ventPaa(t, "kjelda att", func() bool {
		k, _ := v.kviler("x")
		return !k
	})
	if n, err := spyr(); n != 7 || err != nil {
		t.Errorf("fekk %d, %v", n, err)
	}
}

// Heile vegen: /tyding svarar med det som er klart, og segjer kven som
// vantar.
func TestTydingSegjerKvenSomVantar(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	kjeldor = []kjelde{
		{namn: "daud", nett: true, frist: stutt, sok: heng(t)},
		{namn: "kvikk", nett: true, sok: func(context.Context,
			string) (Svar, error) {
			b := Bolk{Yverskrift: "eit kvelv"}
			return Svar{Bolkar: []Bolk{b}}, nil
		}},
	}
	w := httptest.NewRecorder()
	byrja := time.Now()
	tydingVeg(time.Minute)(w, httptest.NewRequest("GET",
		"/tyding?ord=gvelv", nil))
	if tok := time.Since(byrja); tok > romsleg {
		t.Errorf("tok %v", tok)
	}
	var ut TydingSvar
	if err := json.Unmarshal(w.Body.Bytes(), &ut); err != nil {
		t.Fatal(err)
	}
	if len(ut.Kjelder) != 1 || ut.Kjelder[0].Kjelde != "kvikk" ||
		!slices.Equal(ut.Late, []string{"daud"}) {
		t.Errorf("svaret: %+v", ut)
	}
}
