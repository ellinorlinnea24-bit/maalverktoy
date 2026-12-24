package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Eit svar der ei ordbok vantar, skal synast, og spyrjast um att til alle
// hev svara. Daa stend det.
func TestLateAnswerIsAskedAgain(t *testing.T) {
	var late atomic.Bool
	var asked atomic.Int32
	late.Store(true)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path != "/tyding" {
			http.NotFound(w, r)
			return
		}
		asked.Add(1)
		kjelder := `{"kjelde":"aasen","linor":["eit kvelv"]}`
		slutt := `,"late":["naob"]}`
		if !late.Load() {
			kjelder += `,{"kjelde":"naob","linor":["en hvelving"]}`
			slutt = "}"
		}
		io.WriteString(w, `{"kjelder":[`+kjelder+`]`+slutt)
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	look := func() int {
		return len(b.slaaUpp(context.Background(), "gvelv", "",
			"nn").Kjelder)
	}
	if n := look(); n != 1 {
		t.Fatalf("det som var klart, vart ikkje synt: %d", n)
	}
	late.Store(false)
	if n := look(); n != 2 {
		t.Fatalf("spurde ikkje att: %d kjeldor", n)
	}
	before := asked.Load()
	if n := look(); n != 2 || asked.Load() != before {
		t.Errorf("eit heilt svar skal standa i minnet")
	}
	for nykel := range b.minne.ord {
		b.minne.legg(nykel, Ordside{Utg: ordutgaave, Late: true})
		if s, _ := b.minne.hent(nykel); s.Late ||
			!strings.HasSuffix(nykel, "gvelv") {
			t.Errorf("%s: det heile svaret vart skrivi yver", nykel)
		}
	}
}
