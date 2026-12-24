package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Merket gjeng til slaaupp med alle spursmaali um ordet. Trykkjer nokon
// paa det etterpaa, spyr me att um det som vanta, utan merket.
func TestPrefetchIsPassedOn(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+" "+r.Header.Get("X-Prefetch"))
		mu.Unlock()
		switch r.URL.Path {
		case "/tyding":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob","uppslag":`+
				`[{"lemma":"gvelv","klassa":"namnord",`+
				`"tydingar":["kvelv"]}]}]}`)
		case "/soga":
			io.WriteString(w, `{"ord":"gvelv","late":["wiktionary"]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	mux := http.NewServeMux()
	b.apiruter(mux)
	ask := func(mark string) (string, []string) {
		r := httptest.NewRequest("POST", "/api/v1/lookup",
			strings.NewReader(`{"lang":"nn","form":"gvelv"}`))
		r.Header.Set("X-Prefetch", mark)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		mu.Lock()
		defer mu.Unlock()
		got := asked
		asked = nil
		return w.Body.String(), got
	}
	first, got := ask("1")
	if !slices.Contains(got, "/tyding 1") ||
		!slices.Contains(got, "/soga 1") ||
		slices.ContainsFunc(got, func(s string) bool {
			return strings.HasSuffix(s, " ")
		}) {
		t.Errorf("paa fyrehand: %q", got)
	}
	if _, got = ask("1"); len(got) > 0 {
		t.Errorf("same minuttet: %q", got)
	}
	touched, got := ask("")
	if !slices.Equal(got, []string{"/soga "}) || touched != first {
		t.Errorf("trykt: %q\n%s\n%s", got, first, touched)
	}
	if _, got = ask(""); len(got) > 0 {
		t.Errorf("trykt att: %q", got)
	}
}
