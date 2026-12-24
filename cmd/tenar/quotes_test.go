package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// The tiles come without the slow quotes and say that more are coming.
// The second request adds them, and neither source is asked twice.
func TestQuotesComeAfterwards(t *testing.T) {
	var soga, quotes atomic.Int32
	var late atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		slutt := `]}`
		if late.Load() {
			slutt = `],"late":["wikiquote"]}`
		}
		const a, b = `{"tekst":"Fyrste gvelv","maal":"nynorsk",` +
			`"aar":"1901","forfattar":"N. N."}`,
			`{"tekst":"Andre gvelv","maal":"nynorsk",` +
				`"aar":"1850","forfattar":"M. M."}`
		switch r.URL.Path {
		case "/soga":
			soga.Add(1)
			if r.URL.Query().Get("quotes") != "0" {
				t.Error("/soga ventar paa sitati")
			}
			io.WriteString(w, `{"ord":"gvelv","sitat":[`+a+`]}`)
		case "/quotes":
			quotes.Add(1)
			io.WriteString(w, `{"sitat":[`+a+`,`+b+slutt)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, klient: s.Client()}
	want := func(q bool, tal int, pending, isLate bool) {
		t.Helper()
		g, ok := b.soga(context.Background(), "gvelv", "nn", q)
		if !ok || g.SitatTal != tal || g.Pending != pending ||
			g.Late != isLate {
			t.Errorf("quotes %v: %v %+v", q, ok, g)
		}
		if g.Fram == nil || g.Fram.Tekst != "Fyrste gvelv" {
			t.Errorf("det store sitatet skifte: %+v", g.Fram)
		}
	}
	want(false, 1, true, false)
	late.Store(true)
	want(true, 2, false, true)
	want(true, 2, false, true) // stend eit minutt, so ingen vert masa paa
	if n := quotes.Load(); n != 1 {
		t.Errorf("/quotes vart spurd %d gonger", n)
	}

	late.Store(false)
	b.sogaminne.Lock()
	p := b.sogaminne.ord["gvelv"]
	p.til = time.Now().Add(-time.Second)
	b.sogaminne.ord["gvelv"] = p
	b.sogaminne.Unlock()
	want(false, 1, true, false)
	want(true, 2, false, false)
	want(false, 2, false, false)
	if soga.Load() != 2 || quotes.Load() != 2 {
		t.Errorf("spurde %d og %d", soga.Load(), quotes.Load())
	}
}
