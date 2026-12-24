package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// flaky svarar status paa det som inneheld bad, og elles som ordbøkene.
func flaky(t *testing.T, bad *string, status int) *Bibliotek {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		word := r.FormValue("ord")
		if *bad != "" && strings.Contains(r.URL.Path+"?"+word, *bad) {
			http.Error(w, "nei", status)
			return
		}
		switch {
		case r.URL.Path == "/kjede":
			step := `"steg":[{"maal":"norrønt","ord":"x"}]}`
			io.WriteString(w, `{"kjeder":[{"maal":"nynorsk",`+step+
				`,{"maal":"norrønt",`+step+`,{"maal":"engelsk",`+
				step+`]}`)
		case r.URL.Path == "/wiktionary":
			io.WriteString(w, english["/house"])
		case word == "påske" || word == "brød":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob",`+
				`"uppslag":[{"lemma":"`+word+`","klassa":`+
				`"namnord","tydingar":["x"]}]}]}`)
		default:
			io.WriteString(w, `{"kjelder":[]}`)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

// Eit upphav som ikkje kom, vert henta neste gongen.
func TestFailedChainIsAskedAgain(t *testing.T) {
	for _, lang := range []string{"nn", "non", "en"} {
		bad := "/kjede"
		b := flaky(t, &bad, http.StatusBadGateway)
		s := b.slaaUpp(context.Background(), "brød", "", lang)
		if s.Feil != "" || s.heil() || len(s.Kjede) > 0 {
			t.Errorf("%s: %+v", lang, s)
		}
		bad = ""
		s = b.slaaUpp(context.Background(), "brød", "", lang)
		if !s.heil() || len(s.Kjede) == 0 {
			t.Errorf("%s att: %+v", lang, s)
		}
	}
}

// Ein gamal slaaupp hev ikkje /kjede. Daa er det ingen ting aa venta paa.
func TestNoChainServer(t *testing.T) {
	bad := "/kjede"
	b := flaky(t, &bad, http.StatusNotFound)
	s := b.slaaUpp(context.Background(), "brød", "", "nn")
	if !s.heil() || len(s.Kjelder) == 0 {
		t.Errorf("%+v", s)
	}
}

// «paaske» er tomt, og «påske» fekk ikkje svar: daa veit me ikkje at
// ordet ikkje finst.
func TestFailedFormIsAskedAgain(t *testing.T) {
	bad := "?påske"
	b := flaky(t, &bad, http.StatusBadGateway)
	s := b.slaaUpp(context.Background(), "paaske", "", "nn")
	if s.Feil == "" {
		t.Errorf("%+v", s)
	}
	bad = ""
	s = b.slaaUpp(context.Background(), "paaske", "", "nn")
	if s.Form != "påske" || !s.heil() {
		t.Errorf("att: %+v", s)
	}
}
