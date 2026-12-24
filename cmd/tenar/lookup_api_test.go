package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func askWord(t *testing.T, b *Bibliotek, body string) (*http.Response,
	uppslagsline) {
	t.Helper()
	mux := http.NewServeMux()
	b.apiruter(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/lookup",
		strings.NewReader(body)))
	r := w.Result()
	raatt, _ := io.ReadAll(r.Body)
	var l uppslagsline
	if r.StatusCode == 200 {
		if err := json.Unmarshal(raatt, &l); err != nil {
			t.Fatalf("%s: %v", raatt, err)
		}
	}
	return r, l
}

// askWhole spyr att til ingen ting vantar, som telefonen.
func askWhole(t *testing.T, b *Bibliotek, body string) (*http.Response,
	uppslagsline) {
	t.Helper()
	for range 200 {
		r, l := askWord(t, b, body)
		if r.Header.Get("X-Late") == "" {
			return r, l
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s vart aldri heilt", body)
	return nil, uppslagsline{}
}

// Telefonen fær den same lina som i lookup.jsonl, og svaret vert hugsa.
func TestLookupFromPhone(t *testing.T) {
	b := danishBooks(t, true)
	r, l := askWhole(t, b, `{"book":"peer","lang":"","form":"Snig"}`)
	if r.StatusCode != 200 || l.Dict != "ibsen" || l.Form != "snig" ||
		l.Hit != "" || len(l.Entries) != 2 ||
		l.Entries[0].Src != "dansk" || l.Entries[1].Lemma != "snik" {
		t.Errorf("%d %+v", r.StatusCode, l)
	}
	if _, ok := b.minne.hent("ibsen|snig"); !ok {
		t.Error("svaret vart ikkje hugsa")
	}
	for _, body := range []string{"", `{"book":"peer"}`,
		`{"book":"peer","form":"tvo ord"}`} {
		if r, _ := askWord(t, b, body); r.StatusCode != 400 {
			t.Errorf("%s: %d", body, r.StatusCode)
		}
	}
}

// Hev ingi dansk ordbok ordet, er kvart lemma norsk. heads gjev likevel det
// danske ordet, det same som paa vevsida, òg i lookup.jsonl.
func TestDanishHeads(t *testing.T) {
	for _, danish := range []bool{true, false} {
		b := danishBooks(t, true)
		if !danish {
			b.ordbok = withoutDanish(t, b.ordbok)
		}
		_, l := askWhole(t, b, `{"book":"peer","form":"Snig"}`)
		want := []lineHead{{"namnord", "snig"}}
		if !reflect.DeepEqual(l.Heads, want) ||
			l.Entries[len(l.Entries)-1].Lemma != "snik" ||
			!danish && len(l.Entries) != 1 {
			t.Errorf("dansk ordbok %v: %+v", danish, l)
		}
		s, _ := b.minne.hent("ibsen|snig")
		if p := s.Plator()[0]; p.Lemma != want[0].Word ||
			p.Klassa != want[0].Class {
			t.Errorf("vevsida: %+v", p)
		}
		file := b.uppslagi([]ordform{{"ibsen", "snig"}})
		if !strings.Contains(string(file),
			`"heads":[{"class":"namnord","word":"snig"}]`) {
			t.Errorf("lookup.jsonl: %s", file)
		}
	}
	// I ei nynorsk bok er feltet ikkje med.
	_, l := askWhole(t, danishBooks(t, true),
		`{"book":"peer","lang":"nn","form":"snik"}`)
	if len(l.Entries) == 0 || l.Heads != nil {
		t.Errorf("nynorsk: %+v", l)
	}
}

// withoutDanish er slaaupp utan ei dansk ordbok.
func withoutDanish(t *testing.T, whole string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		if q.Has("kjelder") {
			var k []string
			for _, n := range strings.Split(q.Get("kjelder"), ",") {
				if n != "dansk" {
					k = append(k, n)
				}
			}
			q.Set("kjelder", strings.Join(k, ","))
		}
		a, err := http.Get(whole + r.URL.Path + "?" + q.Encode())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer a.Body.Close()
		w.WriteHeader(a.StatusCode)
		io.Copy(w, a.Body)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// Svaret er det same som paa vevsida, i kvart slag bok: danske ord i ei
// dansk bok gjeng um /danish, og lang ſ er s.
func TestLookupAnswersLikeTheWeb(t *testing.T) {
	for _, q := range [][2]string{{"peer", "Snig"},
		{"peer", "gvankesnigen"}, {"peer", "gvelv"},
		{"grammatik", "Gvelv"}, {"grammatik", "Gvankeſnigen"},
		{"grammatik", "snik"}, {"peer", "finstikkje"}} {
		web := danishBooks(t, true)
		s := web.slaaUpp(context.Background(), q[1], q[0], "")
		want := ordform{web.bokslag(q[0], ""), rettOrd(q[1])}.line(s)
		r, l := askWhole(t, danishBooks(t, true), fmt.Sprintf(
			`{"book":%q,"form":%q}`, q[0], q[1]))
		if r.StatusCode != 200 || !reflect.DeepEqual(l, want) {
			t.Errorf("%v: %d %+v, vevsida: %+v", q,
				r.StatusCode, l, want)
		}
	}
}

// Utan ordbok er det ikkje eit svar, og telefonen gøymer det ikkje.
func TestLookupWithoutDictionary(t *testing.T) {
	b := danishBooks(t, true)
	b.ordbok = "http://127.0.0.1:9"
	r, _ := askWord(t, b, `{"book":"grammatik","form":"gvelv"}`)
	if r.StatusCode != http.StatusBadGateway {
		t.Error(r.StatusCode)
	}
}

// Merket er av svaret aaleine: same svaret gjev 304 utan kropp, òg naar
// ei ordbok vantar, og eit nytt svar gjev 200 og eit nytt merke.
func TestLookupETag(t *testing.T) {
	b := danishBooks(t, true)
	mux := http.NewServeMux()
	b.apiruter(mux)
	ask := func(word, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/lookup",
			strings.NewReader(`{"book":"peer","form":"`+word+`"}`))
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	askWhole(t, b, `{"book":"peer","form":"Snig"}`)
	w := ask("Snig", "")
	tag := w.Header().Get("ETag")
	if w.Code != 200 || len(tag) < 10 {
		t.Fatal(w.Code, tag)
	}
	// Pakka er svaret det same, med det same merket.
	r := httptest.NewRequest("POST", "/api/v1/lookup",
		strings.NewReader(`{"book":"peer","form":"Snig"}`))
	r.Header.Set("Accept-Encoding", "gzip")
	z := httptest.NewRecorder()
	defer func(n int) { smallest = n }(smallest)
	smallest = 1
	compress(mux).ServeHTTP(z, r)
	un, err := gzip.NewReader(z.Body)
	if err != nil {
		t.Fatal(z.Header(), err)
	}
	if plain, _ := io.ReadAll(un); string(plain) != w.Body.String() ||
		z.Header().Get("ETag") != tag ||
		z.Header().Get("Content-Length") != "" {
		t.Errorf("gzip: %v %q", z.Header(), plain)
	}
	ask("gvelv", "") // eit anna ord skal ikkje røra merket
	for _, sent := range []string{tag, strings.TrimPrefix(tag, "W/")} {
		w = ask("Snig", sent)
		if w.Code != 304 || w.Body.Len() > 0 ||
			w.Header().Get("ETag") != tag {
			t.Errorf("%s: %d %q", sent, w.Code, w.Body)
		}
	}
	s, _ := b.minne.hent("ibsen|snig")
	s.Kjelder = append(s.Kjelder, Ordkjelda{Kjelde: "aasen",
		Linor: []string{"noko nytt"}})
	b.minne.legg("ibsen|snig", s)
	w = ask("Snig", tag)
	if w.Code != 200 || w.Header().Get("ETag") == tag ||
		!strings.Contains(w.Body.String(), "noko nytt") {
		t.Errorf("nytt svar: %d %s", w.Code, w.Body)
	}
}

// X-Late er med paa 304 òg.
func TestLookupLate304(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path != "/tyding" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, `{"kjelder":[{"kjelde":"aasen","linor":`+
			`["eit kvelv"]}],"late":["naob"]}`)
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	mux := http.NewServeMux()
	b.apiruter(mux)
	tag := ""
	for _, want := range []int{200, 304} {
		r := httptest.NewRequest("POST", "/api/v1/lookup",
			strings.NewReader(`{"lang":"nn","form":"gvelv"}`))
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		tag = w.Header().Get("ETag")
		if w.Code != want || w.Header().Get("X-Late") != "1" {
			t.Errorf("%d, X-Late %q", w.Code,
				w.Header().Get("X-Late"))
		}
	}
}

// Grammatikken er skriven paa dansk. Eit ord dei norske ordbøkene ikkje
// forklaarar, gjeng um det danske grunnordet, og lang ſ er s.
func TestGrammarWordFromPhone(t *testing.T) {
	b := danishBooks(t, true)
	_, l := askWord(t, b, `{"book":"grammatik","form":"Gvankeſnigen"}`)
	if l.Dict != "aasen" || l.Form != "gvankesnigen" || l.Hit != "snig" {
		t.Errorf("%+v", l)
	}
	_, l = askWord(t, b, `{"book":"grammatik","form":"gvelv"}`)
	if l.Miss || l.Hit != "" || l.Entries[0].Lemma != "gvelv" {
		t.Errorf("eit norsk ord: %+v", l)
	}
}
