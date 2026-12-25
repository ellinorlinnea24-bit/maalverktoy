package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Eit gøymt svar med ei avkorta tyding vert synt utan henne, er «late»,
// og fær eit nytt merke so telefonen hentar det att.
func TestCutMeaningsLeaveTheStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "uppslag.json")
	err := os.WriteFile(path, []byte(`{"ibsen|gvelv":{"Ord":"gvelv",`+
		`"Utg":10,"Stamp":7,"Lemmas":["gvelv"],"Heads":{"namnord":`+
		`{"danish":"gvelv"}},"Kjelder":[{"kjelde":"dansk","uppslag":[`+
		`{"lemma":"gvelv","klassa":"namnord","ordbok":"x","tal":2,`+
		`"tydingar":["buet snurr der…","snurr"],`+
		`"doeme":[["a"],["b"]]}]}]}}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	m := readStore(path, time.Hour)
	s, _ := m.hent("ibsen|gvelv")
	u := s.Kjelder[0].Uppslag[0]
	if !s.Late || s.Stamp <= 7 || u.Tal != 0 ||
		len(u.Tydingar)+len(u.Doeme) > 0 {
		t.Errorf("%+v", s)
	}
}

// Den Danske Ordbog stend fyrst, òg naar den gamle hev fleire tydingar, og
// lappen segjer kva bok tydingi er or.
func TestDanishBooksInOrder(t *testing.T) {
	k := []Ordkjelda{{Kjelde: "dansk", Uppslag: []Uppslag{
		{Lemma: "gvelv", Klassa: "namnord", Ordbok: historicalDanish,
			Tydingar: []string{"a", "b"}},
		{Lemma: "gvelv", Klassa: "namnord", Ordbok: "Den Danske Ordbog",
			Tydingar: []string{"c"}}}}}
	k = onlyLemma(k, "gvelv", "namnord", nil)
	if n := len(k[0].Shown()); n != 2 {
		t.Error("ei av bøkene vantar paa lappen:", n)
	}
	p := Ordside{Ord: "gvelv", Kjelder: k}.Plator()
	if len(p) != 1 || p[0].Tyding != "c" ||
		p[0].Kjelda != "Den Danske Ordbog" {
		t.Errorf("%+v", p)
	}
}

// Uppslag for ei heil bok ventar ikkje paa danske artiklar. Er boki dansk,
// kjem dei i køen, og det er ikkje det same som at ei ordbok vantar.
func TestWholeBookArticles(t *testing.T) {
	var query string
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.RawQuery
			io.WriteString(w, `{"late":["dansk"]}`)
		}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, klient: s.Client()}
	var late atomic.Bool
	norwegian, danish := &wholeBook{}, &wholeBook{danish: true}
	b.tydingar(forWholeBook(context.Background(), danish), "gvo", "dansk",
		&late)
	if !strings.Contains(query, "articles=later") || late.Load() ||
		!danish.pending.Load() {
		t.Error(query, late.Load(), danish.pending.Load())
	}
	b.tydingar(forWholeBook(context.Background(), norwegian), "gvo",
		"dansk", &late)
	if !strings.Contains(query, "articles=0") || norwegian.pending.Load() {
		t.Error(query)
	}
	b.tydingar(context.Background(), "gvo", "dansk", &late)
	if strings.Contains(query, "articles") || !late.Load() {
		t.Error(query, late.Load())
	}
}

// Ei dansk bok som er med, fær dei danske tydingane naar artiklane kjem, og
// telefonen fær lina paa nytt daa. Eit svar fraa fyrr fær deim òg.
func TestTakenDanishBookGetsArticles(t *testing.T) {
	articlesAhead = true
	t.Cleanup(func() { articlesAhead = false })
	x, _, _ := aheadRig(t)
	x.b.egne.syn("eiga").Maal = "da"
	var here atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			switch {
			case r.URL.Path != "/tyding":
				http.NotFound(w, r)
			case q.Get("ord") != "katten":
				io.WriteString(w, `{"kjelder":[]}`)
			case here.Load():
				io.WriteString(w, `{"kjelder":[{"kjelde":"dansk",`+
					`"uppslag":[{"lemma":"kat","klassa":"namnord",`+
					`"tydingar":["et husdyr"]}]}]}`)
			default:
				io.WriteString(w, `{"kjelder":[{"kjelde":"naob",`+
					`"uppslag":[{"lemma":"katt","klassa":"namnord",`+
					`"tydingar":["eit husdyr"]}]}],"late":["dansk"]}`)
			}
		}))
	t.Cleanup(s.Close)
	x.b.ordbok, x.b.upphav = s.URL, s.URL
	x.b.ahead.wait = 5 * time.Millisecond
	old := Ordside{Ord: "katten", Utg: ordutgaave, Late: true,
		Kjelder: []Ordkjelda{{Kjelde: "naob", Uppslag: []Uppslag{{
			Lemma: "katt", Klassa: "namnord",
			Ordbok: "x", Tydingar: []string{"gamal"}}}}}}
	x.b.ahead.store.legg("ibsen|katten", old)
	owner := x.in(ownerID, "Eigar", true)
	phone := x.phone(ownerID)
	const path = "/api/v1/books/eiga/lookups"
	get := func(since string) (string, string) {
		w := x.do("GET", path+since, "", "", phone...)
		x.want(w, 200)
		return w.Body.String(), w.Header().Get("X-Since")
	}

	if s := x.take(owner); s.Left != 1 || s.Ready != 1 || s.Waiting != 1 {
		t.Errorf("fyrst: %+v", s)
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 500 {
			if ok() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal(what)
	}
	var since string
	until("det norske kom ikkje", func() (ok bool) {
		var body string
		body, since = get("")
		return strings.Contains(body, "eit husdyr")
	})
	until("«søv» vart ikkje spurt um", func() bool {
		s := x.take(owner)
		return s.Left == 0 && s.Waiting == 1
	})
	here.Store(true)
	x.settled()
	if body, _ := get("?since=" + since); !strings.Contains(body,
		"et husdyr") {
		t.Errorf("etter artikkelen: %q", body)
	}
	if s := x.take(owner); s != (aheadState{Ready: 1}) {
		t.Errorf("sidan: %+v", s)
	}
}

// Til vanleg hentar «Ta med» ingen danske artiklar, og ventar ikkje paa
// nokon. Eit trykk hentar deim som fyrr.
func TestTakenDanishBookFetchesNoArticles(t *testing.T) {
	x, _, _ := aheadRig(t)
	x.b.egne.syn("eiga").Maal = "da"
	var lock sync.Mutex
	var queries []string
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/tyding" {
				http.NotFound(w, r)
				return
			}
			lock.Lock()
			queries = append(queries, r.URL.Query().Get("articles"))
			lock.Unlock()
			io.WriteString(w, `{"kjelder":[]}`)
		}))
	t.Cleanup(s.Close)
	x.b.ordbok, x.b.upphav = s.URL, s.URL
	owner := x.in(ownerID, "Eigar", true)
	if s := x.take(owner); s.Left != 2 || s.Waiting != 0 {
		t.Errorf("fyrst: %+v", s)
	}
	x.settled()
	if s := x.take(owner); s.Left != 0 || s.Waiting != 0 {
		t.Errorf("sidan: %+v", s)
	}
	lock.Lock()
	if len(queries) == 0 || slices.ContainsFunc(queries,
		func(q string) bool { return q != "0" }) {
		t.Errorf("articles=%q", queries)
	}
	queries = nil
	lock.Unlock()
	x.b.slaaUpp(context.Background(), "katten", "", "ibsen")
	lock.Lock()
	defer lock.Unlock()
	if len(queries) == 0 || slices.Contains(queries, "0") {
		t.Errorf("eit trykk: articles=%q", queries)
	}
}

// Ei bok som ventar paa artiklar, stend ikkje i vegen for den neste.
func TestWaitingBookLetsTheNextPass(t *testing.T) {
	a := newAhead(t.TempDir())
	f, g := ordform{"ibsen", "gvelv"}, ordform{"ibsen", "gvank"}
	first := &aheadBook{id: "a", words: []ordform{f}}
	a.books = []*aheadBook{first}
	k, _, _ := a.next()
	if a.done(k, false, true) {
		t.Error("ventar fyrr alle ordi er spurde um")
	}
	a.books = append(a.books, &aheadBook{id: "b", words: []ordform{g}})
	if k, w, _ := a.next(); k.id != "b" || w != g {
		t.Error(k.id, w)
	} else {
		a.done(k, false, false)
	}
	k, w, _ := a.next()
	if k != first || w != f || len(a.books) != 1 {
		t.Error(k.id, w, len(a.books))
	}
	if !a.done(k, false, true) || len(first.articles) != 1 {
		t.Error("ordet vart burte, eller me venta ikkje")
	}
	third := &aheadBook{id: "c", articles: []ordform{g}, second: true}
	a.books = append(a.books, third)
	for _, want := range []*aheadBook{first, third, first} {
		k, _, _ := a.next() // tur um tur
		if k != want {
			t.Error(k.id, "venta", want.id)
		}
		a.done(k, false, true)
	}
	for range 2 {
		k, _, _ := a.next()
		a.done(k, false, false)
	}
	if _, _, more := a.next(); more || len(a.books) > 0 {
		t.Error(a.books)
	}
}
