package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Wiktionary svarar paa um lag ti spursmaal i minuttet, og so 429 til
// minuttet er ute. Eitt ord kann taka fleire av deim. Dei ordi han ikkje
// svara paa, stend i kø her og vert henta i ro og mak, so dei ligg paa
// disken neste gong nokon spyr. Berre ord nokon hev slege upp, kjem hit.
// Dei nokon hev trykt paa, stend fyre dei telefonen spurde um paa fyrehand.
// Køen ligg paa disken òg, so eit ord ikkje vert gløymt naar slaaupp vert
// sett i gang att.

const (
	// Tri ord i minuttet er høgst seks spursmaal; lesaren fær resten.
	laterPause  = 20 * time.Second
	mostLater   = 500   // ord i køen
	mostBook    = 50000 // attaat dei, for bøker lesaren tek med
	mostTitles  = 50    // det meste Wiktionary tek i eitt
	mostRefused = 30    // paa rad, og so kviler me
	laterRest   = time.Hour
	// Køen til ei heil bok er lang, og fili vert skrivi heil. Dett slaaupp
	// imillom, spyr lesaren um dei siste ordi att.
	bookSave = 30 * time.Second
)

type laterWord struct {
	word string
	page bool // sida vantar, og ikkje tydingane

	prefetch bool // ingen hev trykt paa ordet endaa
	book     bool // det kom med ei heil bok («Ta med»), og stend sist
}

// rank er kvar i køen ordet høyrer heime: 0 er trykt paa.
func (w laterWord) rank() int {
	switch {
	case w.book:
		return 2
	case w.prefetch:
		return 1
	}
	return 0
}

func (w laterWord) same(x laterWord) bool {
	return w.word == x.word && w.page == x.page
}

// prefetchHeader stend paa spursmaal ingen ventar paa (SPEC.md, Lookups).
const prefetchHeader = "X-Prefetch"

type prefetchKey struct{}

func withPrefetch(ctx context.Context, yes bool) context.Context {
	return context.WithValue(ctx, prefetchKey{}, yes)
}

// markPrefetch tek merket fraa spursmaalet inn i ctx.
func markPrefetch(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(prefetchHeader) == "1" {
			r = r.WithContext(withPrefetch(r.Context(), true))
		}
		next.ServeHTTP(w, r)
	})
}

type laterQueue struct {
	pause time.Duration
	rest  time.Duration // etter mostRefused
	// tappedPause er pausa fyre eit ord nokon hev trykt paa; 0 er pause.
	tappedPause time.Duration
	wake        chan struct{} // nokon trykte paa eit ord: ikkje kvil lenger
	// get hentar eit ord; nil er Wiktionary (laterWord.fetch).
	get func(context.Context, laterWord) error
	// have segjer um ordet alt er henta; nil er nei.
	have func(laterWord) bool

	sync.Mutex
	saving  *time.Timer // køen vert skriven naar han gjeng
	file    string      // tom: køen er berre i minnet
	waiting []laterWord
	exists  map[string]bool // Wiktionary hev sagt at ordet finst
	running bool
}

var later = &laterQueue{pause: laterPause, rest: laterRest,
	wake: make(chan struct{}, 1)}

// savedWord er eit ord i fili, i den rekkja det stod.
type savedWord struct {
	Word     string `json:"word"`
	Page     bool   `json:"page,omitempty"`
	Prefetch bool   `json:"prefetch,omitempty"`
	Book     bool   `json:"book,omitempty"`
}

// open tek att køen fraa sist, og held han i file etterpaa. Berre tenaren
// gjer det: eit uppslag i terminalen skal ikkje røra køen hans.
func (q *laterQueue) open(file string) {
	var words []savedWord
	raw, err := osLes(file)
	if err == nil {
		err = json.Unmarshal(raw, &words)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Println("wiktionary-køen:", err)
	}
	q.Lock()
	defer q.Unlock()
	q.file = file
	for _, w := range words {
		x := laterWord{w.Word, w.Page, w.Prefetch, w.Book}
		if w.Word != "" && (q.have == nil || !q.have(x)) {
			q.place(x)
		}
	}
	q.start()
}

// save skriv køen. Laasen er teken.
func (q *laterQueue) save() {
	if q.file == "" {
		return
	}
	words := make([]savedWord, len(q.waiting))
	for i, w := range q.waiting {
		words[i] = savedWord{w.word, w.page, w.prefetch, w.book}
	}
	if raw, err := json.Marshal(words); err == nil {
		osSkriv(q.file, raw)
	}
}

// saveSoon skriv køen um eit bil. Laasen er teken.
func (q *laterQueue) saveSoon() {
	if q.file == "" || q.saving != nil {
		return
	}
	q.saving = time.AfterFunc(bookSave, func() {
		q.Lock()
		defer q.Unlock()
		q.saving = nil
		q.save()
	})
}

// start hentar ordi, um ingen gjer det. Laasen er teken.
func (q *laterQueue) start() {
	if !q.running && len(q.waiting) > 0 {
		q.running = true
		go q.run()
	}
}

// refused set ordet i køen naar svaret var 429, 5xx eller ingen ting.
func (q *laterQueue) refused(ctx context.Context, w laterWord) {
	if merketI(ctx).mellombels() {
		q.add(ctx, w)
	}
}

func (q *laterQueue) add(ctx context.Context, w laterWord) {
	w.prefetch, _ = ctx.Value(prefetchKey{}).(bool)
	w.prefetch = w.prefetch || w.book
	q.Lock()
	defer q.Unlock()
	switch placed := q.place(w); {
	case placed && w.book:
		q.saveSoon()
	case placed:
		q.save()
	}
	q.start()
	if !w.prefetch {
		select {
		case q.wake <- struct{}{}:
		default:
		}
	}
}

// place set w i køen, sist av dei med same rank. Eit ord som alt stend
// der, flyt fram naar nokon trykkjer paa det. Er køen full, gjev det siste
// ordet paa fyrehand plassen sin. Ordi til heile bøker hev plass for seg.
func (q *laterQueue) place(w laterWord) bool {
	i := slices.IndexFunc(q.waiting, w.same)
	single := q.upTo(1)
	last := single - 1
	switch {
	case i >= 0 && w.rank() >= q.waiting[i].rank():
		return false
	case i >= 0:
		q.waiting = slices.Delete(q.waiting, i, i+1)
	case w.book:
		if len(q.waiting)-single >= mostBook {
			return false
		}
	case single < mostLater:
	case w.prefetch || !q.waiting[last].prefetch:
		return false
	default:
		q.waiting = slices.Delete(q.waiting, last, last+1)
	}
	q.waiting = slices.Insert(q.waiting, q.upTo(w.rank()), w)
	return true
}

// upTo er kor mange ord fremst i køen som hev rank eller lægre.
func (q *laterQueue) upTo(rank int) int {
	n := slices.IndexFunc(q.waiting, func(w laterWord) bool {
		return w.rank() > rank
	})
	if n < 0 {
		return len(q.waiting)
	}
	return n
}

// tapped er kor mange ord fremst i køen nokon hev trykt paa.
func (q *laterQueue) tapped() int { return q.upTo(0) }

func (q *laterQueue) run() {
	for refused := 0; ; {
		q.breathe()
		if refused >= mostRefused {
			q.takeRest()
			refused = 0
		}
		q.Lock()
		if len(q.waiting) == 0 {
			q.running, q.exists = false, nil
			q.Unlock()
			return
		}
		first, titles := q.waiting[0], q.unknown()
		q.Unlock()

		ctx, stop := context.WithTimeout(context.WithValue(
			withPrefetch(context.Background(), first.prefetch),
			merkenykel{}, &nettmerke{}), hentefrist)
		var err error
		if len(titles) > 1 {
			err = q.sort(ctx, titles)
		} else {
			err = q.fetch(ctx, first)
		}
		again := merketI(ctx).mellombels() || ctx.Err() != nil
		stop()
		if again {
			refused++
			continue
		}
		refused = 0
		if len(titles) > 1 && err == nil {
			continue
		}
		q.drop(first.same)
	}
}

// breathe er pausa millom ordi. Eit trykk kortar henne.
func (q *laterQueue) breathe() {
	if q.tappedPause == 0 {
		time.Sleep(q.pause)
		return
	}
	q.Lock()
	tapped := q.tapped() > 0
	q.Unlock()
	if !tapped {
		select {
		case <-q.wake:
		case <-time.After(q.pause):
			return
		}
	}
	time.Sleep(q.tappedPause)
}

// takeRest ventar naar Wiktionary ikkje vil svara, til nokon trykkjer paa
// eit nytt ord eller rest er ute. Det fyrste ordet gjeng bak dei andre av
// same slaget, um det er det han ikkje toler.
func (q *laterQueue) takeRest() {
	q.Lock()
	if len(q.waiting) > 1 {
		first := q.waiting[0]
		n := q.upTo(first.rank())
		copy(q.waiting, q.waiting[1:n])
		q.waiting[n-1] = first
		q.save()
	}
	q.Unlock()
	select { // eit trykk fraa fyrr
	case <-q.wake:
	default:
	}
	t := time.NewTimer(q.rest)
	defer t.Stop()
	select {
	case <-q.wake:
	case <-t.C:
	}
}

func (q *laterQueue) fetch(ctx context.Context, w laterWord) error {
	if q.get != nil {
		return q.get(ctx, w)
	}
	return w.fetch(ctx)
}

// fetch legg svaret paa disken.
func (w laterWord) fetch(ctx context.Context) (err error) {
	if w.page {
		_, err = wiktionaryParse(ctx, w.word)
	} else {
		_, err = sokWiktionary(ctx, w.word)
	}
	return err
}

// unknown er ordi me ikkje veit um finst. Eit ord med stor bokstav vert
// ikkje spurt um i hop: svaret kann gjelda ei sida med eit anna namn.
// Hev nokon trykt paa eitt slikt ord, er det snøggast aa henta det med ein
// gong; dei paa fyrehand kann venta med aa verta sorterte.
func (q *laterQueue) unknown() (titles []string) {
	n := q.tapped()
	for i, w := range q.waiting {
		if i == n && n > 0 && len(titles) < 2 {
			return nil
		}
		if !w.page && !q.exists[w.word] && len(titles) < mostTitles &&
			w.word == strings.ToLower(w.word) &&
			!strings.ContainsAny(w.word, "|#<>[]{}_") {
			titles = append(titles, w.word)
		}
	}
	return titles
}

func (q *laterQueue) drop(gone func(laterWord) bool) {
	q.Lock()
	defer q.Unlock()
	var left []laterWord
	soon := true // berre ord til heile bøker
	for _, w := range q.waiting {
		if !gone(w) {
			left = append(left, w)
		} else if !w.book {
			soon = false
		}
	}
	q.waiting = left
	if soon && len(left) > 0 {
		q.saveSoon()
	} else {
		q.save()
	}
}

// sort spyr um mange ord i eitt, og hugsar dei som ikkje finst.
func (q *laterQueue) sort(ctx context.Context, titles []string) error {
	missing, err := wiktionaryMissing(ctx, titles)
	if err != nil {
		return err
	}
	for w := range missing {
		stig := wiktionaryFile("wiktionary-tyding", w)
		if stig != "" {
			osSkriv(stig, nil)
		}
	}
	q.drop(func(w laterWord) bool { return !w.page && missing[w.word] })
	q.Lock()
	defer q.Unlock()
	if q.exists == nil {
		q.exists = map[string]bool{}
	}
	for _, t := range titles {
		q.exists[t] = true
	}
	return nil
}

// wiktionaryMissing er dei av titles som ikkje hev nokor sida.
func wiktionaryMissing(ctx context.Context,
	titles []string) (map[string]bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		wiktionaryTekstAPI+"?"+url.Values{
			"action":        {"query"},
			"titles":        {strings.Join(titles, "|")},
			"format":        {"json"},
			"formatversion": {"2"},
		}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)
	resp, err := wiktionaryKlient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}
	var svar struct {
		Query struct {
			Pages []struct {
				Title   string `json:"title"`
				Missing bool   `json:"missing"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&svar); err != nil {
		return nil, err
	}
	asked := map[string]bool{}
	for _, t := range titles {
		asked[t] = true
	}
	missing := map[string]bool{}
	for _, p := range svar.Query.Pages {
		if p.Missing && asked[p.Title] {
			missing[p.Title] = true
		}
	}
	return missing, nil
}
