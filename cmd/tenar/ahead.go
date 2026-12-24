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
	"context"
	"log"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

var aheadStage = stage{sources: quickStage.sources,
	norwegian: quickStage.norwegian, ahead: true}

const (
	aheadRest  = 2 * time.Second       // etter eit ord ei ordbok fekk
	aheadLocal = 50 * time.Millisecond // snøggare enn so: or bufferen
	aheadPause = time.Minute           // naar slaaupp ikkje svarar
	aheadFails = 10                    // paa rad; daa gjev me upp
	aheadWrite = time.Minute           // millom kvar gong fili vert skrivi
)

type aheadWords struct {
	store *uppslagsminne
	rest  time.Duration
	pause time.Duration

	sync.Mutex
	books   []*aheadBook
	running bool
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
	return &aheadWords{rest: aheadRest, pause: aheadPause,
		store: readStore(filepath.Join(dir, "ahead.json"), aheadWrite)}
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
			continue
		}
		if x, ok := b.minne.hent(f.nykel()); ok && x.Utg == ordutgaave {
			continue
		}
		words = append(words, f)
	}
	s.Left = len(words)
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
	if s, ok := b.ahead.has(key); ok && !again {
		return s
	}
	if s, ok := b.minne.hent(key); ok && s.Utg == ordutgaave {
		return s
	}
	ctx, stop := context.WithTimeout(context.Background(), lookupLimit)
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
	}
	return s
}
