package main

// Ei bok lesaren tek med seg («Ta med»), fær ordi sine slegne upp paa
// fyrehand, so lappen er der utan nett òg, og kjem med ein gong elles.
// Berre desse bøkene: ei bok hev tvo til ti tusund former, og NAOB skal
// ikkje faa so mange spursmaal for ei bok ingen les.
//
// Eitt ord um gongen, med ein kvil etter kvart som gjekk ut paa nettet.
// Wiktionary er ikkje med, og ikkje upphavet: han segjer 429 etter eit
// titals ord. Trykkjer lesaren paa ordet, kjem resten daa.
//
// Svari ligg for seg sjølve (ahead.json). I uppslagsminnet hadde kvart av
// deim gjeve alle dei norske bøkene ny rev, og telefonen hadde henta deim
// paa nytt heile natti.

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"aasen/internal/bok"
)

var aheadStage = stage{sources: quickStage.sources,
	norwegian: quickStage.norwegian, ahead: true}

const (
	aheadRest  = 2 * time.Second       // etter eit ord ei ordbok fekk
	aheadLocal = 50 * time.Millisecond // snøggare enn so: or bufferen
	aheadPause = time.Minute           // naar slaaupp ikkje svarar
	aheadFails = 10                    // paa rad; daa gjev me upp

)

type aheadWords struct {
	store *uppslagsminne
	rest  time.Duration
	pause time.Duration

	sync.Mutex
	books   []*aheadBook
	running bool
	old     map[string]bool // svar utan døme (isOld)
}

// aheadBook er ei bok i køen. again er ordi der ei ordbok vanta; dei fær
// éin sjanse til naar resten er gjort.
type aheadBook struct {
	b            *Bibliotek // lesaren sitt
	id           string
	words, again []ordform
	second       bool
}

func newAhead(dir string) *aheadWords {
	a := &aheadWords{rest: aheadRest, pause: aheadPause,
		old:   map[string]bool{},
		store: readStore(filepath.Join(dir, "ahead.json"), storeWrite)}
	a.store.stampNew()
	for key, s := range a.store.ord {
		if s.withoutExamples() {
			a.old[key] = true
		}
	}
	return a
}

// isOld segjer um svaret er fraa fyrr dømi kom med. Det gjeld til boki
// vert teki med paa nytt, og daa vert ordet spurt um éin gong til.
func (a *aheadWords) isOld(key string) bool {
	a.Lock()
	defer a.Unlock()
	return a.old[key]
}

func (a *aheadWords) renewed(key string) {
	a.Lock()
	defer a.Unlock()
	delete(a.old, key)
}

// has er svaret paa ei form, um ho er spurd um. Det er tomt naar ingi
// ordbok kjende ho.
func (a *aheadWords) has(key string) (Ordside, bool) {
	if a == nil {
		return Ordside{}, false
	}
	s, ok := a.store.hent(key)
	return s, ok && s.Utg == ordutgaave
}

// aheadState er kor langt ei bok er komi. Ready er ordi som er slegne upp
// paa fyrehand; skifter det, hev nettlesaren gamle uppslag.
type aheadState struct {
	Left  int `json:"left"`
	Ready int `json:"ready"`
}

// takeAhead set boki i køen, um noko vantar. nil: ho finst ikkje.
func (b *Bibliotek) takeAhead(id string) *aheadState {
	m := b.model(id)
	if m == nil || b.ahead == nil {
		return nil
	}
	s, words := b.aheadState(m)
	a := b.ahead
	a.Lock()
	defer a.Unlock()
	i := a.index(b, id)
	switch {
	case i >= 0:
		s.Left = max(1, len(a.books[i].words)+len(a.books[i].again))
	case len(words) > 0:
		a.books = append(a.books, &aheadBook{b: b, id: id, words: words})
		log.Printf("%d ord aa slaa upp paa fyrehand", len(words))
		if !a.running {
			a.running = true
			go a.walk()
		}
	}
	return s
}

// aheadState er kor langt boki m er komi, og ordi som vantar.
func (b *Bibliotek) aheadState(m *bok.Bok) (*aheadState, []ordform) {
	id := m.Id
	var words []ordform
	s := &aheadState{}
	for _, f := range former(m, func(lang string) string {
		return b.bokslag(id, lang)
	}) {
		if isForeign(f.slag) {
			continue // berre Wiktionary kjenner det
		}
		if x, ok := b.ahead.has(f.nykel()); ok {
			if x.answers() {
				s.Ready++
			}
			if b.ahead.isOld(f.nykel()) {
				words = append(words, f)
			}
			continue
		}
		if x, ok := b.minne.hent(f.nykel()); ok && x.Utg == ordutgaave {
			continue
		}
		words = append(words, f)
	}
	s.Left = len(words)
	return s, words
}

// aheadLines er svari som ikkje er med i bokpakka, som lookup.jsonl. Dei
// kjem for seg, so boki ikkje fær ny rev kvar natt. Eit tomt svar er ikkje
// med: Wiktionary er ikkje spurd endaa. since er merket fraa eit svar fyrr,
// og daa er berre det med som er nytt sidan; next er merket til neste gong.
func (b *Bibliotek) aheadLines(m *bok.Bok, since string) (lines []byte,
	next string) {
	if b.ahead == nil {
		return nil, ""
	}
	forms := b.former(m)
	after, next := b.ahead.store.cursor(forms, since)
	var out bytes.Buffer
	to := json.NewEncoder(&out)
	to.SetEscapeHTML(false)
	for _, f := range forms {
		if s, ok := b.minne.hent(f.nykel()); ok && s.Utg == ordutgaave {
			continue
		}
		if s, ok := b.ahead.has(f.nykel()); ok && s.answers() &&
			(after < 0 || s.Stamp > after) {
			to.Encode(f.line(s))
		}
	}
	return out.Bytes(), next
}

// aheadRoutes er «Ta med» for telefonen (SPEC.md, Taking a book along).
// Vevlesaren hev det same under /offline/.
func (b *Bibliotek) aheadRoutes(mux *http.ServeMux) {
	const path = " /api/v1/books/{id}/lookups"
	mux.HandleFunc("POST"+path, func(w http.ResponseWriter,
		r *http.Request) {
		if s := b.takeAhead(r.PathValue("id")); s != nil {
			svarJSON(w, s)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("DELETE"+path, func(w http.ResponseWriter,
		r *http.Request) {
		id := r.PathValue("id")
		m := b.model(id)
		if m == nil {
			http.NotFound(w, r)
			return
		}
		b.leaveAhead(id)
		s, _ := b.aheadState(m)
		svarJSON(w, s)
	})
	mux.HandleFunc("GET"+path, func(w http.ResponseWriter,
		r *http.Request) {
		m := b.model(r.PathValue("id"))
		if m == nil {
			http.NotFound(w, r)
			return
		}
		since := r.URL.Query().Get("since")
		body, next := b.aheadLines(m, since)
		if next != "" {
			w.Header().Set("X-Since", next)
		}
		// Merket er veikt: det er det same um svaret er pakka eller ei.
		sum := sha256.Sum256(body)
		tag := `"` + hex.EncodeToString(sum[:12]) + `"`
		h := w.Header()
		h.Set("Vary", "Accept-Encoding")
		if since == "" { // elles er svaret berre eit stykke av lista
			h.Set("ETag", "W/"+tag)
		}
		if since == "" && strings.TrimPrefix(r.Header.Get("If-None-Match"),
			"W/") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.Set("Content-Type", "application/x-ndjson; charset=utf-8")
		if !acceptsGzip(r) {
			w.Write(body)
			return
		}
		h.Set("Content-Encoding", "gzip")
		z := zippers.Get().(*gzip.Writer)
		z.Reset(w)
		z.Write(body)
		z.Close()
		z.Reset(io.Discard)
		zippers.Put(z)
	})
}

// leaveAhead tek boki or køen naar lesaren legg henne att.
func (b *Bibliotek) leaveAhead(id string) {
	if b.ahead == nil {
		return
	}
	b.ahead.Lock()
	defer b.ahead.Unlock()
	if i := b.ahead.index(b, id); i >= 0 {
		b.ahead.books = slices.Delete(b.ahead.books, i, i+1)
	}
}

func (a *aheadWords) index(b *Bibliotek, id string) int {
	return slices.IndexFunc(a.books, func(x *aheadBook) bool {
		return x.b == b && x.id == id
	})
}

// next er det neste ordet. Det stend i køen til done tek det burt.
func (a *aheadWords) next() (*aheadBook, ordform, bool) {
	a.Lock()
	defer a.Unlock()
	for len(a.books) > 0 {
		k := a.books[0]
		if len(k.words) == 0 && !k.second {
			k.words, k.again, k.second = k.again, nil, true
		}
		if len(k.words) > 0 {
			return k, k.words[0], true
		}
		a.books = a.books[1:]
		log.Printf("ei bok hev alle ordi sine")
	}
	a.running = false
	return nil, ordform{}, false
}

func (a *aheadWords) done(k *aheadBook, missing bool) {
	a.Lock()
	defer a.Unlock()
	if missing && !k.second {
		k.again = append(k.again, k.words[0])
	}
	k.words = k.words[1:]
}

func (a *aheadWords) walk() {
	fails := 0
	for {
		k, f, ok := a.next()
		if !ok {
			return
		}
		start := time.Now()
		s := k.b.lookUpAhead(f, k.second)
		a.done(k, s.Missing || s.Feil != "")
		if s.Feil != "" {
			if fails++; fails == aheadFails {
				a.giveUp()
				return
			}
			time.Sleep(a.pause)
			continue
		}
		fails = 0
		if time.Since(start) > aheadLocal {
			time.Sleep(a.rest)
		}
	}
}

// giveUp tømer køen. Neste gong lesaren opnar boki, tek me til att der me
// slapp.
func (a *aheadWords) giveUp() {
	a.Lock()
	defer a.Unlock()
	a.books, a.running = nil, false
	log.Printf("ordboki svarar ikkje; ventar med ordi paa fyrehand")
}

// lookUpAhead slær upp eitt ord og hugsar svaret, um det so er tomt.
// Tvo bøker kann ha same ordet, og lesaren kann ha trykt paa det.
func (b *Bibliotek) lookUpAhead(f ordform, again bool) Ordside {
	key := f.nykel()
	if s, ok := b.ahead.has(key); ok && !again && !b.ahead.isOld(key) {
		return s
	}
	if s, ok := b.minne.hent(key); ok && s.Utg == ordutgaave {
		b.ahead.renewed(key)
		return s
	}
	ctx, stop := context.WithTimeout(
		forWholeBook(context.Background()), lookupLimit)
	defer stop()
	var s Ordside
	if f.slag == "non" {
		s = b.slaaUppNorrønt(ctx, f.form, aheadStage)
	} else {
		s = b.lookUp(ctx, f.form, f.slag, aheadStage)
	}
	if s.Utg != ordutgaave { // eit gamalt svar, for di ingen svara no
		s.Feil = noAnswer
	}
	if s.Feil == "" {
		s.Late = true // Wiktionary og upphavet vantar
		b.ahead.store.legg(key, s)
		b.ahead.renewed(key)
	}
	return s
}
