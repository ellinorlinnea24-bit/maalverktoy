package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Trykkjer nokon paa eit nytt ord, kjem svaret so snart ei ordbok hev ei
// tyding. NAOB og upphavet er med naar telefonen spyr att, og upphavet er
// for grunnforma NAOB gav.
func TestPhoneGetsTheMeaningFirst(t *testing.T) {
	naob, soga := make(chan struct{}), make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"gvelv",`+
				`"class":"namnord","norwegian":["kvelv"]}]}`)
		case "/tyding":
			entry := func(source, lemma string) string {
				return `{"kjelde":"` + source + `","uppslag":[{` +
					`"lemma":"` + lemma + `","klassa":"namnord",` +
					`"tydingar":["tak"]}]}`
			}
			if strings.Contains(q.Get("kjelder"), "naob") {
				<-naob
				io.WriteString(w, `{"kjelder":[`+
					entry("naob", "kvelv")+`]}`)
				return
			}
			k := ""
			if q.Get("ord") == "gvelv" {
				k = entry("dansk", "gvelv")
			}
			io.WriteString(w, `{"kjelder":[`+k+`]}`)
		case "/soga":
			<-soga
			io.WriteString(w, `{"ord":"`+q.Get("ord")+`","upphav":[`+
				`{"klassa":"namnord","rot":{"maal":"norrønt",`+
				`"ord":"`+q.Get("ord")+`"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	const body = `{"book":"peer","form":"gvelv"}`
	r, l := askWord(t, b, body) // stend her um han ventar
	if r.Header.Get("X-Late") != "1" || !l.Late || len(l.Entries) != 1 ||
		l.Entries[0].Src != "dansk" || l.Origins != nil {
		t.Errorf("fyrst: %+v", l)
	}
	close(naob)
	for range 200 {
		if r, l = askWord(t, b, body); len(l.Entries) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r.Header.Get("X-Late") != "1" || len(l.Entries) != 2 ||
		l.Entries[1].Lemma != "kvelv" ||
		l.Origins != nil {
		t.Errorf("utan upphavet: %+v", l)
	}
	close(soga)
	_, l = askWhole(t, b, body)
	if len(l.Origins) != 1 || l.Origins[0].Chain[0].Word != "kvelv" ||
		l.Late {
		t.Errorf("heilt: %+v", l)
	}
}

// Eit ord paa fyrehand ventar ikkje paa upphavet, men det vert henta.
func TestPrefetchDoesNotWaitForTheOrigin(t *testing.T) {
	b, asked := historyBooks(t, "", 300*time.Millisecond)
	mux := http.NewServeMux()
	b.apiruter(mux)
	r := httptest.NewRequest("POST", "/api/v1/lookup",
		strings.NewReader(`{"lang":"nn","form":"gvelv"}`))
	r.Header.Set("X-Prefetch", "1")
	w := httptest.NewRecorder()
	start := time.Now()
	mux.ServeHTTP(w, r)
	if d := time.Since(start); d > 250*time.Millisecond ||
		w.Header().Get("X-Late") != "1" {
		t.Errorf("%v %v", d, w.Header())
	}
	for range 200 {
		if s, _ := b.minne.hent("nn|gvelv"); s.History != nil {
			if asked.Load() != 1 {
				t.Errorf("spurde %d gonger", asked.Load())
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("upphavet vart ikkje hugsa")
}
