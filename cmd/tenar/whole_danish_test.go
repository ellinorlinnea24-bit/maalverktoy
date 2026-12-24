package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

// Uppslag for ei heil bok hentar ingen danske artiklar.
func TestWholeBookFetchesNoArticles(t *testing.T) {
	var query string
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.RawQuery
			io.WriteString(w, `{}`)
		}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, klient: s.Client()}
	var late atomic.Bool
	b.tydingar(forWholeBook(context.Background()), "gvo", "dansk", &late)
	if !strings.Contains(query, "articles=0") {
		t.Error(query)
	}
	b.tydingar(context.Background(), "gvo", "dansk", &late)
	if strings.Contains(query, "articles") {
		t.Error(query)
	}
}
