package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Med since kjem berre dei nye linone, og heile lista naar merket er
// ukjent eller vantar.
func TestLookupsSince(t *testing.T) {
	x, _, _ := aheadRig(t)
	x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	get := func(since string) (forms, next string) {
		t.Helper()
		path := "/api/v1/books/eiga/lookups"
		if since != "" {
			path += "?since=" + since
		}
		w := x.do("GET", path, "", "", auth...)
		x.want(w, 200)
		var got []string
		for _, l := range strings.Split(w.Body.String(), "\n") {
			var line uppslagsline
			if l == "" {
				continue
			}
			if err := json.Unmarshal([]byte(l), &line); err != nil {
				t.Fatal(err)
			}
			got = append(got, line.Form)
		}
		if (w.Header().Get("ETag") == "") != (since != "") {
			t.Errorf("since %q: ETag %q", since,
				w.Header().Get("ETag"))
		}
		return strings.Join(got, " "), w.Header().Get("X-Since")
	}
	put := func(form, meaning string) {
		x.b.ahead.store.legg("nn|"+form, Ordside{Ord: form,
			Utg: ordutgaave, Late: true, Kjelder: []Ordkjelda{{
				Kjelde: "naob", Uppslag: []Uppslag{{Lemma: form, Klassa: "namnord",
					Tydingar: []string{meaning}}}}}})
	}
	want := func(what, since, forms string) string {
		t.Helper()
		got, next := get(since)
		if got != forms || next == "" {
			t.Errorf("%s: %q, want %q; %q", what, got, forms, next)
		}
		return next
	}

	start := want("empty", "", "")
	put("katten", "eit husdyr")
	one := want("the first word", start, "katten")
	if again := want("nothing new", one, ""); again != one {
		t.Errorf("%q became %q", one, again)
	}
	put("katten", "eit husdyr")
	want("the same answer", one, "")
	put("søv", "kviler")
	two := want("one more", one, "søv")
	put("katten", "eit rovdyr")
	three := want("a new answer", two, "katten")
	want("everything", "", "katten søv")
	for _, s := range []string{"x", "-", "x-1", "7", one + "9999",
		strings.Split(one, "-")[0] + "--1"} {
		want("unknown "+s, s, "katten søv")
	}

	// Merki held naar tenaren vert sett i gang paa nytt.
	store := x.b.ahead.store
	store.sti = filepath.Join(t.TempDir(), "ahead.json")
	store.write()
	x.b.ahead.store = readStore(store.sti, time.Hour)
	x.b.ahead.store.stampNew()
	want("started again", three, "")
	want("started again, older", two, "katten")

	// Er det komi nye former i boki, er gamle svar ogso nye.
	m := x.b.model("eiga")
	m.Delar[0].Blokker = append(m.Delar[0].Blokker,
		para("a1.b2", "Hunden"))
	want("another text", three, "katten søv")
}

// Klokka kann gaa attende, men merki veks.
func TestStampsGrow(t *testing.T) {
	m := &uppslagsminne{ord: map[string]Ordside{}}
	ahead := time.Now().Add(time.Hour).UnixMilli()
	m.ord["nn|a"] = Ordside{Ord: "a", Stamp: ahead}
	m.stampNew()
	if s := m.legg("nn|b", Ordside{Ord: "b"}); s.Stamp != ahead+1 {
		t.Errorf("%d after %d", s.Stamp, ahead)
	}
}
