package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// spellings er ei ordbok der den danske ordlista berre hev namnet
// «saaledes», og «således» hev tydingi. «gvaad» hev ingen ei tyding til.
// asked er formene det vart spurt um.
func spellings(t *testing.T) (b *Bibliotek, asked func(string) bool) {
	name := func(word string) string {
		return `{"kjelde":"dansk","linor":["Ordbog over det danske ` +
			`Sprog  ` + word + `  adv."]}`
	}
	entries := map[string]string{
		"saaledes": name("saaledes"),
		"således": `{"kjelde":"ordbokapi","uppslag":[{"lemma":` +
			`"således","klassa":"biord","tydingar":["slik"]}]}`,
		"gvaadet": name("gvaadet"),
		"gvåd": `{"kjelde":"ordbokapi","uppslag":[{"lemma":` +
			`"gvåd","klassa":"namnord","tydingar":["gissing"]}]}`,
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path != "/tyding" {
			http.NotFound(w, r)
			return
		}
		word := r.URL.Query().Get("ord")
		mu.Lock()
		seen[word] = true
		mu.Unlock()
		e := entries[word]
		if strings.Contains(e, "ordbokapi") && !strings.Contains(
			r.URL.Query().Get("kjelder"), "ordbokapi") {
			e = ""
		}
		io.WriteString(w, `{"kjelder":[`+e+`]}`)
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
			minne: &uppslagsminne{ord: map[string]Ordside{}}},
		func(word string) bool {
			mu.Lock()
			defer mu.Unlock()
			return seen[word]
		}
}

// Eit treff utan tyding stoggar ikkje leitingi: «saaledes» er «således».
func TestSpellingWithMeaning(t *testing.T) {
	for _, dict := range []string{"nn", "nb", "aasen"} {
		for _, st := range []stage{firstStage, quickStage, wholeStage} {
			b, _ := spellings(t)
			for _, word := range []string{"saaledes", "Saaledes"} {
				s := b.lookUp(context.Background(), word, dict,
					st)
				p := s.Plator()[0]
				if s.Form != "således" || p.Tyding != "slik" {
					t.Errorf("%s %s: %+v", dict, word, s)
				}
			}
		}
	}
}

// Hev ingi av stavemaatane ei tyding, stend det fyrste treffet, og me
// gissar ikkje paa grunnformer.
func TestSpellingWithoutMeaning(t *testing.T) {
	b, asked := spellings(t)
	s := b.lookUp(context.Background(), "gvaadet", "nn", wholeStage)
	if s.Form != "" || len(s.Kjelder) != 1 ||
		s.Kjelder[0].Kjelde != "dansk" || asked("gvåd") {
		t.Errorf("%+v", s)
	}
}

// Dei tome svari fraa fyrr vert spurde um att, og berre dei.
func TestSpellingEdition(t *testing.T) {
	empty := []Ordkjelda{{Kjelde: "dansk", Linor: []string{"adv."}}}
	told := []Ordkjelda{{Kjelde: "naob",
		Uppslag: []Uppslag{{Tydingar: []string{"slik"}}}}}
	for _, d := range []struct {
		key  string
		k    []Ordkjelda
		want int
	}{
		{"nn|saaledes", empty, 7},
		{"ibsen|saaledes", empty, 7},
		{"nn|saaledes", told, ordutgaave},
		{"nn|gvelv", empty, ordutgaave},
		{"aasen|gvelv", empty, ordutgaave},
		{"non|saaledes", empty, ordutgaave},
		{"en|Kettle", empty, ordutgaave},
	} {
		s := Ordside{Utg: 7, Kjelder: d.k}
		if n := liftEdition(d.key, s); n != d.want {
			t.Errorf("%s: %d", d.key, n)
		}
	}
}
