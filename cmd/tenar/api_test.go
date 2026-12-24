package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/drill"
	"aasen/internal/epub"
	"aasen/internal/tei"
)

func (x rig) phone(account string) []string {
	x.t.Helper()
	tok, err := x.g.access.newSession(session{Account: account,
		Phone: true})
	if err != nil {
		x.t.Fatal(err)
	}
	return []string{"Authorization", "Bearer " + tok}
}

func TestBookZip(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	var list []bokpost
	w := x.do("GET", "/api/v1/library", "", "", auth...)
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		w := x.do("GET", "/api/v1/books/"+p.Id+".zip", "", "", auth...)
		x.want(w, 200)
		// bytes is a guess, so the list need not make the package
		if d := w.Body.Len() - p.Bytes; d*d > 300*300 {
			t.Errorf("%s: %d bytes, said %d", p.Id, w.Body.Len(),
				p.Bytes)
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()),
			int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Open("book.json")
		if err != nil {
			t.Fatal(err)
		}
		var head struct {
			Id, Rev string
			Parts   []struct{ Id string }
		}
		data, _ := io.ReadAll(f)
		if json.Unmarshal(data, &head) != nil || head.Id != p.Id ||
			head.Rev != p.Rev || len(head.Parts) == 0 {
			t.Errorf("%s", data)
		}
		for _, d := range head.Parts {
			_, err := z.Open("parts/" + d.Id + ".json")
			if err != nil {
				t.Error(err)
			}
		}
		etag := w.Header().Get("ETag")
		w = x.do("GET", "/api/v1/books/"+p.Id+".zip", "", "",
			append(auth, "If-None-Match", etag)...)
		x.want(w, 304)
	}
	x.want(x.do("GET", "/api/v1/books/grammatik", "", "", auth...), 404)
}

func line(dev string, seq int, rest string) string {
	return fmt.Sprintf(`{"dev":%q,"seq":%d,`+
		`"t":"2026-12-21T08:14:03+01:00",%s}`, dev, seq, rest)
}

const newCard = `"type":"card.add","card":"word:grammatik:hest",` +
	`"kind":"word","book":"grammatik","form":"Hest",` +
	`"text":"ein Hest","answer":"hest"`

func events(l ...string) string {
	return `{"events":[` + strings.Join(l, ",") + `]}`
}

// webThenPhone reads on the web, and then a phone sends its place, some
// time from now. It gives the place kept, and the ones in the log by
// time.
func webThenPhone(t *testing.T, x rig, phone time.Duration) (string,
	[]string) {
	t.Helper()
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/leseplass", owner,
		"bok=grammatik&del=1&brok=0.2"), 204)
	x.want(x.do("POST", "/api/v1/log", "", events(fmt.Sprintf(
		`{"dev":"phone","seq":1,"t":%q,"type":"place",`+
			`"book":"grammatik","part":"a1","frac":0}`,
		time.Now().Add(phone).Format(time.RFC3339Nano))),
		x.phone(ownerID)...), 200)
	var parts []string
	var state []drill.Event
	x.b.kort.Look(func(s *drill.State) {
		state = append(state, s.Places["grammatik"])
	})
	for _, raw := range x.b.kort.Since(nil) {
		e, err := drill.ParseEvent(raw)
		if err != nil {
			t.Fatal(err)
		}
		if e.Type == drill.Place {
			state = append(state, e)
		}
	}
	slices.SortStableFunc(state[1:], func(a, b drill.Event) int {
		return a.T.Compare(b.T)
	})
	for _, e := range state[1:] {
		parts = append(parts, e.Part)
	}
	if kept := delId(x.b.plass.hent("grammatik").Del); kept !=
		state[0].Part {
		t.Errorf("%s is kept, but the log says %s", kept,
			state[0].Part)
	}
	return state[0].Part, parts
}

// The web saves a place in a file, and it is in the log only when a
// phone asks. A place from a phone must not take it away unseen.
func TestPhonePlaceAfterWeb(t *testing.T) {
	for _, c := range []struct {
		name, kept, logged string
		phone              time.Duration
	}{
		{"older", "a2", "a1 a2", -time.Hour},
		// the phone wins, and the web's is there to go back to
		{"newer", "a1", "a2 a1", time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			kept, logged := webThenPhone(t, newRig(t), c.phone)
			if l := strings.Join(logged, " "); kept != c.kept ||
				l != c.logged {
				t.Errorf("kept %s of %s, want %s of %s",
					kept, l, c.kept, c.logged)
			}
		})
	}
}

// A phone may send before all the books are read in.
func TestPhonePlaceAtStart(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	x.want(x.do("POST", "/leseplass", owner,
		"bok=eiga&del=0&brok=0.5"), 204)
	shelf := x.b.egne.etter["eiga"].syn.Swap(nil) // not read yet
	x.b.egne.nr.Add(1)
	x.b.egne.klar = make(chan struct{})
	done := make(chan int)
	go func() {
		w := x.do("POST", "/api/v1/log", "", events(fmt.Sprintf(
			`{"dev":"phone","seq":1,"t":%q,"type":"place",`+
				`"book":"eiga","part":"a1","frac":0}`,
			time.Now().Add(time.Hour).Format(time.RFC3339Nano))),
			auth...)
		done <- w.Code
	}()
	select {
	case <-done:
		t.Error("the phone's place was taken in too early")
	case <-time.After(50 * time.Millisecond):
		x.b.egne.etter["eiga"].syn.Store(shelf)
		x.b.egne.nr.Add(1)
		close(x.b.egne.klar)
		if c := <-done; c != 200 {
			t.Errorf("got %d", c)
		}
	}
	if n := len(x.b.kort.Since(nil)); n != 2 {
		t.Errorf("%d places in the log", n)
	}
}

// A phone that was away sends what happened, twice, and gets the rest.
func TestLogFromPhone(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	auth := x.phone(ownerID)
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=grammatik&ord=ku&tekst=ei+ku"), 200)

	add := line("phone", 1, newCard)
	// it says right, but the answer was another
	wrong := line("phone", 2, `"type":"answer",`+
		`"card":"word:grammatik:hest","chose":"ku","right":true`)
	right := line("phone", 3, `"type":"answer",`+
		`"card":"word:grammatik:hest","chose":"hest"`)
	mark := line("phone", 4, `"type":"mark.set","mark":"m1","x":[1,2]`)
	post := func(body string) (int, map[string]any) {
		w := x.do("POST", "/api/v1/log", "", body, auth...)
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	if c, v := post(events(add, right)); c != 409 || v["have"] == nil {
		t.Errorf("gap: %d %v", c, v)
	}
	for range 2 {
		c, v := post(events(add, wrong, right, mark))
		if c != 200 {
			t.Fatalf("%d %v", c, v)
		}
		p := v["progress"].(map[string]any)
		if p["stjerner"] != 1.0 {
			t.Errorf("%v", p)
		}
	}
	w := x.do("GET", "/api/v1/log?have=phone:4", "", "", auth...)
	if s := w.Body.String(); !strings.Contains(s, "word:grammatik:ku") ||
		strings.Contains(s, "phone") {
		t.Errorf("log: %s", s)
	}
	w = x.do("GET", "/api/v1/log", owner, "")
	if !strings.Contains(w.Body.String(), `"x":[1,2]`) {
		t.Error("the mark is not passed on whole")
	}
	w = x.do("GET", "/api/v1/log", friend, "")
	if s := w.Body.String(); strings.Contains(s, "hest") {
		t.Errorf("the friend has the owner's log: %s", s)
	}
	x.want(x.do("GET", "/api/v1/log?have=x", owner, ""), 400)
	x.want(x.do("POST", "/api/v1/log", owner, events(add),
		"Origin", "https://evil.example"), 403)
}

func TestBadEvents(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	future := strings.Replace(line("phone", 1, newCard), "2026-12-21",
		time.Now().Add(72*time.Hour).Format("2006-01-02"), 1)
	for name, l := range map[string]string{
		"future": future,
		"wrong id": line("phone", 1, strings.Replace(newCard,
			"hest\"", "ku\"", 1)),
		"no type":   line("phone", 1, `"card":"x"`),
		"no card":   line("phone", 1, `"type":"answer"`),
		"half card": line("phone", 1, `"type":"card.add","card":"x"`),
		"no text": line("phone", 1, strings.Replace(newCard,
			"ein Hest", "", 1)),
		"dev": line("../x", 1, newCard),
		"seq": line("phone", 0, newCard),
		"frac": line("phone", 1,
			`"type":"place","book":"b","frac":2`),
		"long": line("phone", 1, newCard+`,"y":"`+
			strings.Repeat("y", 17<<10)+`"`),
	} {
		w := x.do("POST", "/api/v1/log", owner, events(l))
		if w.Code != 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	x.want(x.do("POST", "/api/v1/log", owner,
		strings.Repeat("x", storstSending+1)), 413)
	w := x.do("GET", "/api/v1/log", owner, "")
	if !strings.Contains(w.Body.String(), `"events":[]`) {
		t.Errorf("something was kept: %s", w.Body)
	}
}

// A newer phone sends kinds and events this server has not heard of. They
// are kept, and the cards it does know go on as before.
func TestUnknownFromPhone(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	hum := line("phone", 1, `"type":"card.add","card":"hum:7",`+
		`"kind":"hum","book":"grammatik","text":{"tune":[1,2]}`)
	for range 2 {
		w := x.do("POST", "/api/v1/log", owner, events(hum,
			line("phone", 2, `"type":"answer","card":"hum:7",`+
				`"chose":"la","right":true`),
			line("phone", 3, `"type":"wave","card":4,"n":"far"`),
			line("phone", 4, newCard)))
		x.want(w, 200)
		s := w.Body.String()
		if !strings.Contains(s, `"stjerner":1`) ||
			!strings.Contains(s, `"forfalne":1`) {
			t.Errorf("progress: %s", s)
		}
	}
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=grammatik&ord=ku&tekst=ei+ku"), 200)
	w := x.do("GET", "/kort/neste", owner, "")
	if s := w.Body.String(); !strings.Contains(s, "word:grammatik:") {
		t.Errorf("asked: %s", s)
	}
	w = x.do("GET", "/api/v1/log", owner, "")
	if s := w.Body.String(); !strings.Contains(s, hum) ||
		!strings.Contains(s, `"n":"far"`) {
		t.Errorf("not passed on whole: %s", s)
	}
}

// The newest place counts, wherever it came from.
func TestPlacesMeet(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	place := func(seq int, at time.Time, del int) string {
		return fmt.Sprintf(`{"dev":"phone","seq":%d,"t":%q,`+
			`"type":"place","book":"grammatik","part":"a%d",`+
			`"frac":0.5}`, seq, at.Format(time.RFC3339Nano), del)
	}
	last := func() (part string, n int) {
		var v struct{ Events []drill.Event }
		w := x.do("GET", "/api/v1/log", owner, "")
		json.Unmarshal(w.Body.Bytes(), &v)
		var at time.Time
		for _, e := range v.Events {
			if e.Type == drill.Place && !e.T.Before(at) {
				part, at = e.Part, e.T
			}
		}
		return part, len(v.Events)
	}
	x.want(x.do("POST", "/leseplass", owner,
		"bok=grammatik&del=0&brok=0.2"), 204)
	last()
	if p, n := last(); p != "a1" || n != 1 {
		t.Errorf("%s, %d events", p, n)
	}
	now := time.Now()
	for i, at := range []time.Time{now.Add(-time.Hour),
		now.Add(time.Hour)} {
		x.want(x.do("POST", "/api/v1/log", owner,
			events(place(i+1, at, 2))), 200)
		front := x.do("GET", "/", owner, "").Body.String()
		if newer := i == 1; strings.Contains(front,
			`href="/bibliotek/del/1"`) != newer {
			t.Errorf("the front page, newer: %v", newer)
		}
	}
	if p, n := last(); p != "a2" || n != 3 {
		t.Errorf("%s, %d events", p, n)
	}
}

// Fær maskina eit nytt namn, fær tenaren ein ny dev. Lesaren er den same,
// og telefonen skal ikkje leggja burt loggen sin.
func TestLogKeepsTheReader(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Ven", false)
	read := func(path, who string) (v struct{ Dev, Lesar string }) {
		w := x.do("GET", path, who, "")
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := read("/api/v1/log", owner)
	if before.Dev == "" || before.Lesar == "" ||
		before.Lesar != read("/cards/deck", owner).Lesar {
		t.Errorf("%+v", before)
	}
	if f := read("/api/v1/log", friend); f.Lesar == "" ||
		f.Lesar == before.Lesar {
		t.Errorf("the friend is the owner: %+v", f)
	}

	// As if the server had started on a machine with another name.
	path := filepath.Join(x.cards, "dev.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]string
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	d["host"] = "-"
	data, _ = json.Marshal(d)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	x.b.kort.Log = drill.OpenLog(x.cards)
	after := read("/api/v1/log", owner)
	if after.Dev == before.Dev || after.Lesar != before.Lesar {
		t.Errorf("before %+v, after %+v", before, after)
	}
}

// Utgaavone av same verket hev same work, og edition er det same namnet
// som paa vevsida. Gamle felt stend som fyrr.
func TestLibraryEditions(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	for _, s := range [][3]string{
		{"spel-paa", "Spelet paa Tunet, 1. versjon", "1850"},
		{"spel-pa", "Spelet på Tunet, 2. versjon", "1875"},
		{"anna", "Eit anna spel", "1860"}} {
		p := &tei.Stykke{Id: s[0], Tittel: s[1], Aar: s[2],
			Akter: []tei.Akt{{Tittel: "FØRSTE AKT"}}}
		x.b.stykke = append(x.b.stykke, p)
		x.b.modell.leggStykke(p, t.TempDir())
	}
	x.b.egne = prøvekatalog(t,
		&epub.Bok{Id: "ny", Tittel: "Spelet på Tunet",
			Forfattar: "Ibsen, Henrik", Maal: "nb", Utgjeven: "2013",
			Kapittel: []epub.Kapittel{{Tittel: "Ein", Tekst: "x"}}},
		&epub.Bok{Id: "eiga", Tittel: "Oppdikta bok", Utgjeven: "2001",
			Kapittel: []epub.Kapittel{{Tittel: "Ein", Tekst: "x"}}})
	w := x.do("GET", "/api/v1/library", "", "", x.phone(ownerID)...)
	var list []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	works := map[any]int{}
	for _, p := range list {
		id := p["id"].(string)
		if p["work"] == nil || p["title"] == "" || p["rev"] == "" {
			t.Errorf("%v", p)
		}
		works[p["work"]]++
		got[id] = fmt.Sprint(p["work"], " ", p["edition"])
	}
	const work = "henrik-ibsen.spelet-pa-tunet "
	for id, want := range map[string]string{
		"spel-paa": work + "1. versjon, 1850",
		"spel-pa":  work + "2. versjon, 1875",
		"ny":       work + "Bokmål, 2013",
		"anna":     "henrik-ibsen.eit-anna-spel <nil>",
	} {
		if got[id] != want {
			t.Errorf("%s: %q, want %q", id, got[id], want)
		}
	}
	// The year in the file is no name when there is one edition.
	if !strings.HasSuffix(got["eiga"], " <nil>") || len(works) != 4 {
		t.Errorf("%v, %v", got, works)
	}
}
