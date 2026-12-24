package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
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

// Telefonen fær den same lina som i lookup.jsonl, og svaret vert hugsa.
func TestLookupFromPhone(t *testing.T) {
	b := danishBooks(t, true)
	r, l := askWord(t, b, `{"book":"peer","lang":"","form":"Snig"}`)
	if r.StatusCode != 200 || l.Dict != "ibsen" || l.Form != "snig" ||
		l.Hit != "snik" || l.Miss || len(l.Entries) == 0 {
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
		r, l := askWord(t, danishBooks(t, true), fmt.Sprintf(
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
