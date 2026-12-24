package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// aheadRig er ei bok paa eit norsk maal og ei ordbok som skriv upp kva
// ho vert spurd um. «katten» stend i ordboki, «søv» ikkje.
func aheadRig(t *testing.T) (rig, func() []string, func(string)) {
	x := newRig(t)
	var mu sync.Mutex
	var asked []string
	mode := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		q := r.URL.Query()
		asked = append(asked, r.URL.Path+" "+q.Get("ord")+" "+
			q.Get("kjelder"))
		switch {
		case mode == "down":
			http.Error(w, "nede", 500)
		case r.URL.Path != "/tyding":
			http.NotFound(w, r)
		case q.Get("ord") == "katten":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob","uppslag":[`+
				`{"lemma":"katt","klassa":"namnord",`+
				`"tydingar":["eit husdyr"]}]}]}`)
		case mode == "late":
			io.WriteString(w, `{"kjelder":[],"late":["naob"]}`)
		default:
			io.WriteString(w, `{"kjelder":[]}`)
		}
	}))
	t.Cleanup(s.Close)
	x.b.ordbok, x.b.upphav = s.URL, s.URL
	x.b.ahead.rest, x.b.ahead.pause = 0, 0
	x.b.egne = prøvekatalog(t, &epub.Bok{Id: "eiga",
		Tittel: "Oppdikta bok", Kapittel: []epub.Kapittel{{
			Tittel:  "Ein",
			Blokker: []*bok.Blokk{para("a1.b1", "Katten søv")}}}})
	x.b.egne.syn("eiga").Maal = "nn"
	return x, func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), asked...)
		}, func(m string) {
			mu.Lock()
			defer mu.Unlock()
			mode = m
		}
}

func (x rig) take(cookie string) (s aheadState) {
	x.t.Helper()
	w := x.do("POST", "/offline/eiga/lookups", cookie, "")
	x.want(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		x.t.Fatal(err)
	}
	return s
}

func (x rig) settled() {
	x.t.Helper()
	for range 500 {
		x.b.ahead.Lock()
		on := x.b.ahead.running
		x.b.ahead.Unlock()
		if !on {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	x.t.Fatal("køen vert aldri tom")
}

// Berre ei bok som er med, fær ordi sine, og Wiktionary og upphavet vert
// ikkje spurde.
func TestWordsAhead(t *testing.T) {
	x, asked, _ := aheadRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.want(x.do("GET", "/offline/eiga", owner, ""), 200)
	x.want(x.do("GET", "/offline/eiga/lookups", owner, ""), 200)
	x.want(x.do("POST", "/offline/eiga/lookups", friend, ""), 404)
	x.want(x.do("POST", "/offline/eiga/lookups", "", ""), 401)
	if n := asked(); len(n) != 0 {
		t.Fatalf("spurde utan at boki var med: %q", n)
	}
	rev := func() string {
		p, err := x.b.bokpost("eiga")
		if err != nil || p == nil {
			t.Fatal(p, err)
		}
		return p.Rev
	}
	before := rev()

	if s := x.take(owner); s.Left != 2 || s.Ready != 0 {
		t.Errorf("fyrst: %+v", s)
	}
	x.settled()
	first := asked()
	if len(first) != 2 {
		t.Errorf("tvo ord, og ordboki fekk %q", first)
	}
	for _, a := range first {
		if strings.Contains(a, "wiktionary") ||
			strings.HasPrefix(a, "/kjede") {
			t.Errorf("spurde %q", a)
		}
	}
	// Eit tomt svar er òg eit svar: «søv» vert ikkje spurt um att.
	if s := x.take(owner); s.Left != 0 || s.Ready != 1 {
		t.Errorf("sidan: %+v", s)
	}
	if rev() != before {
		t.Error("boki fekk ny rev; telefonen hentar alt paa nytt")
	}
	w := x.do("GET", "/offline/eiga/lookups", owner, "")
	var m meduppslag
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Ord) != 1 || !strings.Contains(m.Ord["nn|katten"],
		"eit husdyr") {
		t.Errorf("%+v", m.Ord)
	}

	// Lappen kjem or minnet, og resten vert spurt um daa.
	s := x.b.lookUpNow(context.Background(), "Katten", "eiga", "", 0)
	if !s.answers() || s.Pending != 2 {
		t.Errorf("lappen: %+v", s)
	}
	if _, ok := x.b.minne.hent("nn|katten"); !ok {
		t.Error("ordet lesaren trykte paa, vart ikkje hugsa")
	}
}

// Vantar ei ordbok, fær ordet éin sjanse til, og ikkje fleire.
func TestAheadAsksOnceMore(t *testing.T) {
	x, asked, set := aheadRig(t)
	owner := x.in(ownerID, "Eigar", true)
	set("late")
	x.take(owner)
	x.settled()
	n := 0
	for _, a := range asked() {
		if strings.HasPrefix(a, "/tyding søv ") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("spurde %d gonger: %q", n, asked())
	}
}

// Er slaaupp nede, stend ordi att til neste gong boki vert opna.
func TestAheadWhenTheDictionaryIsDown(t *testing.T) {
	x, _, set := aheadRig(t)
	owner := x.in(ownerID, "Eigar", true)
	set("down")
	x.take(owner)
	x.settled()
	set("")
	if s := x.take(owner); s.Left != 2 || s.Ready != 0 {
		t.Errorf("%+v", s)
	}
	x.settled()
	if s := x.take(owner); s.Left != 0 || s.Ready != 1 {
		t.Errorf("%+v", s)
	}
}

// Ei bok lesaren legg att, gjeng ut or køen.
func TestAheadStops(t *testing.T) {
	x, asked, _ := aheadRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.b.ahead.Lock()
	x.b.ahead.running = true // ingen gjeng enno
	x.b.ahead.Unlock()
	x.take(owner)
	if s := x.take(owner); s.Left != 2 || len(x.b.ahead.books) != 1 {
		t.Errorf("%+v, %d i køen", s, len(x.b.ahead.books))
	}
	x.want(x.do("DELETE", "/offline/eiga/lookups", owner, ""), 204)
	x.b.ahead.walk()
	if n := asked(); len(n) != 0 {
		t.Errorf("spurde %q", n)
	}
}

// Telefonen tek boki med seg med teiknet sitt, og hentar svari for seg.
func TestAheadForThePhone(t *testing.T) {
	x, asked, _ := aheadRig(t)
	x.in(ownerID, "Eigar", true)
	x.in(friendID, "Kari", false)
	const path = "/api/v1/books/eiga/lookups"
	phone, other := x.phone(ownerID), x.phone(friendID)
	state := func(method string) (s aheadState) {
		t.Helper()
		w := x.do(method, path, "", "", phone...)
		x.want(w, 200)
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	get := func(hdr ...string) *httptest.ResponseRecorder {
		return x.do("GET", path, "", "", append(hdr, phone...)...)
	}
	for _, method := range []string{"GET", "POST", "DELETE"} {
		x.want(x.do(method, path, "", "", other...), 404)
		x.want(x.do(method, path, "", ""), 401)
	}
	p, _ := x.b.bokpost("eiga")
	empty := get()
	x.want(empty, 200)
	if empty.Body.Len() != 0 || len(asked()) != 0 {
		t.Errorf("fyre: %q, %q", empty.Body, asked())
	}

	// DELETE tek henne or køen, og ordi vantar framleis.
	x.b.ahead.Lock()
	x.b.ahead.running = true // ingen gjeng enno
	x.b.ahead.Unlock()
	if s := state("POST"); s != (aheadState{Left: 2}) {
		t.Errorf("%+v", s)
	}
	if s := state("DELETE"); s != (aheadState{Left: 2}) ||
		len(x.b.ahead.books) != 0 {
		t.Errorf("%+v, %d i køen", s, len(x.b.ahead.books))
	}
	x.b.ahead.walk()

	state("POST")
	x.settled()
	if s := state("POST"); s != (aheadState{Ready: 1}) {
		t.Errorf("%+v", s)
	}
	w := get()
	tag := w.Header().Get("ETag")
	var l uppslagsline
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatalf("%s: %v", w.Body, err)
	}
	if l.Dict != "nn" || l.Form != "katten" || l.Entries[0].Lemma !=
		"katt" || tag == "" || tag == empty.Header().Get("ETag") {
		t.Errorf("%+v, %s", l, tag)
	}
	for _, sent := range []string{tag, strings.TrimPrefix(tag, "W/")} {
		if n := get("If-None-Match", sent); n.Code != 304 ||
			n.Body.Len() != 0 || n.Header().Get("ETag") != tag {
			t.Errorf("%s: %d %q", sent, n.Code, n.Body)
		}
	}
	z := get("Accept-Encoding", "gzip")
	r, err := gzip.NewReader(z.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(r)
	if string(plain) != w.Body.String() ||
		z.Header().Get("Content-Encoding") != "gzip" ||
		z.Header().Get("ETag") != tag {
		t.Errorf("gzip: %v %q", z.Header(), plain)
	}
	if q, _ := x.b.bokpost("eiga"); q.Rev != p.Rev {
		t.Error("boki fekk ny rev")
	}

	// Eit ord nokon trykkjer paa, gjeng yver i pakka.
	x.b.lookUpNow(context.Background(), "Katten", "eiga", "", 0)
	if n := get(); n.Body.Len() != 0 {
		t.Errorf("stend tvo stader: %q", n.Body)
	}
}
