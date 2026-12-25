package main

import (
	"context"
	"sync"
	"time"
)

// Lappen ventar ikkje paa dei trege ordbøkene. Eit nytt ord kjem i tri
// umgangar, og kvar av deim veit meir enn den fyrre:
//
//	first  det som ligg paa disken, og ordbokapi: 30 til 200 ms
//	quick  alle utan Wiktionary; NAOB brukar 0,3 til 1 s paa kvar sida
//	whole  Wiktionary òg: 0,1 til 3 s, og 429 etter eit titals ord
//
// Upphavet (/kjede) kjem or Wiktionary, so berre den siste spyr um det.
// Det siste er slaaUpp, so svaret i minnet er det same som um lappen
// hadde venta. Sida spyr etter neste umgangen med /ord?shown=.

// stage er kven ein umgang spyr.
type stage struct {
	sources   string
	norwegian string // av deim, i lookUpDanish
	chain     bool   // spyr um upphavet òg
	ahead     bool   // lesaren ventar ikkje
}

var (
	firstStage = stage{sources: "dansk,ordbokapi,ordbank,aasen",
		norwegian: "ordbokapi,ordbank,aasen"}
	quickStage = stage{sources: "dansk,naob,ordbokapi,svenska," +
		"ordbank,aasen,maallekken", norwegian: norwegianSources}
	wholeStage = stage{sources: tydingKjelder,
		norwegian: norwegianSources, chain: true}
)

const (
	firstLimit  = 900 * time.Millisecond
	lookupLimit = 20 * time.Second // heile uppslaget i bakgrunnen
	retryLate   = 45 * time.Second // etter 429; Wiktionary bed um 36 s
	mostRetries = 3
	mostAtOnce  = 3
)

// flights samlar like spursmaal: den andre ventar paa svaret til den
// fyrste.
type flights struct {
	sync.Mutex
	running map[string]*flight
	rest    map[string]time.Time // complete: ikkje att fyrr
}

type flight struct {
	done chan struct{}
	side Ordside // naar done er stengd
}

// turns held talet paa heile uppslag i gang nede.
var turns = make(chan struct{}, mostAtOnce)

// start køyrer work i bakgrunnen, um han ikkje alt gjeng for key, og gjev
// ferdi.
func (f *flights) start(key string, work func() Ordside) *flight {
	f.Lock()
	defer f.Unlock()
	if c := f.running[key]; c != nil {
		return c
	}
	if f.running == nil {
		f.running = map[string]*flight{}
	}
	c := &flight{done: make(chan struct{})}
	f.running[key] = c
	go func() {
		defer func() {
			f.Lock()
			delete(f.running, key)
			f.Unlock()
			close(c.done)
		}()
		c.side = work()
	}()
	return c
}

// wait er false naar lesaren gjekk sin veg fyrst.
func (c *flight) wait(ctx context.Context) bool {
	select {
	case <-c.done:
		return true
	case <-ctx.Done():
		return false
	}
}

func (f *flights) wait(ctx context.Context, key string) {
	f.Lock()
	c := f.running[key]
	f.Unlock()
	if c != nil {
		c.wait(ctx)
	}
}

// lookUpNow er svaret til lappen. shown er umgangen han alt syner, 0 naar
// han er ny. Pending i svaret er umgangen det kom fraa, naar det kjem ein
// til; elles 0.
func (b *Bibliotek) lookUpNow(ctx context.Context,
	word, book, lang string, shown int) Ordside {
	word = rettOrd(word)
	dict := b.bokslag(book, lang)
	key := dict + "|" + word
	if word == "" {
		return Ordside{}
	}
	if shown >= 2 {
		b.whole.wait(ctx, key)
	}
	s, ok := b.minne.hent(key)
	if !ok || s.Utg != ordutgaave {
		if x, there := b.ahead.has(key); there && x.answers() {
			// No er ordet slege upp, og skal gjelda i alle bøkene.
			b.minne.legg(key, x)
			s, ok = x, true
		}
	}
	if !ok || s.Utg != ordutgaave {
		// Lesaren kann gaa sin veg; svaret gjeng i minnet likevel.
		free := context.WithoutCancel(ctx)
		slow := dict != "non" && !isForeign(dict)
		quick := b.quick.start(key, func() Ordside {
			if slow {
				<-b.startFirst(free, key, word, dict).done
			}
			return b.quickAnswer(free, word, book, lang)
		})
		if slow && shown == 0 {
			first := b.startFirst(free, key, word, dict)
			if first.wait(ctx) && first.side.answers() {
				s = first.side
				s.Pending = 1
				return s
			}
		}
		if !quick.wait(ctx) {
			return Ordside{Ord: word, Feil: noAnswer}
		}
		s = quick.side
	}
	if s.Late && s.Feil == "" &&
		b.complete(key, word, book, lang, 0) && shown < 2 {
		s.Pending = 2
	}
	return s
}

func (b *Bibliotek) startFirst(ctx context.Context,
	key, word, dict string) *flight {
	return b.first.start(key, func() Ordside {
		ctx, stop := context.WithTimeout(ctx, firstLimit)
		defer stop()
		return b.lookUp(ctx, word, dict, firstStage)
	})
}

// answers segjer um lappen hev ei tyding aa syna.
func (s Ordside) answers() bool {
	return s.Feil == "" && len(s.Kjelder) > 0 && s.Plator()[0].Tyding != ""
}

func (b *Bibliotek) quickAnswer(ctx context.Context,
	word, book, lang string) Ordside {
	ctx, stop := context.WithTimeout(ctx, lookupLimit)
	defer stop()
	dict := b.bokslag(book, lang)
	if dict != "non" && !isForeign(dict) {
		s := b.lookUp(ctx, word, dict, quickStage)
		if s.Feil == "" && len(s.Kjelder) > 0 {
			return s
		}
	}
	return b.slaaUpp(ctx, word, book, lang)
}

// complete gjer uppslaget heilt i bakgrunnen, og freistar att sidan naar
// ei ordbok framleis vantar. Han segjer um noko er i gang.
func (b *Bibliotek) complete(key, word, book, lang string,
	tried int) bool {
	b.whole.Lock()
	wait := time.Now().Before(b.whole.rest[key]) &&
		b.whole.running[key] == nil
	b.whole.Unlock()
	if wait && tried == 0 {
		return false
	}
	b.whole.start(key, func() Ordside {
		turns <- struct{}{}
		defer func() { <-turns }()
		ctx, stop := context.WithTimeout(context.Background(),
			lookupLimit)
		defer stop()
		s := b.slaaUpp(ctx, word, book, lang)
		if !s.Late && s.Feil == "" {
			return s
		}
		pause := retryLate << tried
		b.whole.Lock()
		if b.whole.rest == nil {
			b.whole.rest = map[string]time.Time{}
		}
		b.whole.rest[key] = time.Now().Add(pause)
		b.whole.Unlock()
		if tried < mostRetries {
			time.AfterFunc(pause, func() {
				b.complete(key, word, book, lang, tried+1)
			})
		}
		return s
	})
	return true
}
