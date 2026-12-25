package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Upphavet kjem or Wiktionary og kann vera treigt. Tydingi ventar ikkje
// paa det, korkje i norske eller danske bøker, men det kjem etterpaa.
func TestMeaningDoesNotWaitForTheChain(t *testing.T) {
	chain := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"gvelv",`+
				`"class":"namnord","norwegian":["gvelv"]}]}`)
		case "/tyding":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob",`+
				`"uppslag":[{"lemma":"gvelv","klassa":"namnord",`+
				`"tydingar":["tak"]}]}]}`)
		case "/kjede":
			<-chain
			io.WriteString(w, `{"kjeder":[{"maal":"dansk","steg":[`+
				`{"maal":"norrønt","ord":"gvelfr"}]},{"maal":`+
				`"nynorsk","steg":[{"maal":"norrønt",`+
				`"ord":"gvelfr"}]}]}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer s.Close()
	books := map[string]*Bibliotek{}
	for _, lang := range []string{"nn", "ibsen"} {
		b := &Bibliotek{ordbok: s.URL, upphav: s.URL,
			klient: s.Client(),
			minne:  &uppslagsminne{ord: map[string]Ordside{}}}
		books[lang] = b
		start := time.Now()
		for range 2 {
			r, l := askWord(t, b, `{"lang":"`+lang+
				`","form":"gvelv"}`)
			if len(l.Entries) != 1 || len(l.Chain) > 0 ||
				r.Header.Get("X-Late") != "1" {
				t.Errorf("%s: %+v", lang, l)
			}
		}
		if d := time.Since(start); d > firstLimit/2 {
			t.Errorf("%s: venta %v", lang, d)
		}
	}
	close(chain)
	for lang, b := range books {
		_, l := askWhole(t, b, `{"lang":"`+lang+`","form":"gvelv"}`)
		if len(l.Chain) != 1 || l.Chain[0].Word != "gvelfr" {
			t.Errorf("%s heilt: %+v", lang, l)
		}
	}
}
