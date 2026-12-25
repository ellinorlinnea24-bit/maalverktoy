package main

// Heile artiklar or Den Danske Ordbog og Ordbog over det danske Sprog.
//
// Listone paa disken hev ordi, men ikkje tydingane, og DanNet kortar av
// meir enn helvti av sine. Difor hentar me sjølve artikkelen, han som
// ordboksappen til DSL syner. Sidone paa ordnet.dk ligg attum ei
// botsperra; ws.dsl.dk hev den same teksti utan.
//
// Berre artiklar um ord nokon slær upp, vert henta, og kvar av deim éin
// gong: sida ligg paa disken sidan (ordnet_folder.go), òg den som segjer at
// ordet ikkje finst. Eit trykk hentar med ein gong, og det som ikkje rakk
// fram, stend i ein kø som hjaa Wiktionary. Ordi telefonen spyr um paa
// fyrehand, hentar ingen ting. articles=later set ordi i ei heil bok sist i
// køen; lesaren brukar det ikkje no.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	bookDDO = "ddo"
	bookODS = "ods"

	nameDDO = "Den Danske Ordbog"
	nameODS = "Ordbog over det danske Sprog"

	// Safari segjer alltid «10_15_7», kva Mac han enn køyrer paa.
	safariName = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
		"AppleWebKit/605.1.15 (KHTML, like Gecko) " +
		"Version/27.2 Safari/605.1.15"

	articleGap = time.Second // millom artiklane, i snitt
	// Køen tek annankvar tur, so eit trykk ikkje lyt venta paa han.
	articlePause = 2 * articleGap
	articleRest  = 15 * time.Minute
)

var (
	articleURL    = "https://ws.dsl.dk/"
	articleClient = nettklient()
	articleShare  sharing
	articlePace   = &pace{gap: articleGap, burst: 4}
)

// article er éin artikkel i ei av dei tvo bøkene.
type article struct{ book, id string }

func (a article) String() string { return a.book + "/" + a.id }

func parseArticle(s string) article {
	book, id, _ := strings.Cut(s, "/")
	return article{book, id}
}

// cached gjev tydingane, um artikkelen er henta. Hev boki ingen slik
// artikkel, er han henta og tom.
func (a article) cached() (senses []sense, ok bool) {
	raw, err := osLes(a.file())
	if err != nil {
		return nil, false
	}
	if a.book == bookODS {
		return parseODS(raw), true
	}
	return parseDDO(raw), true
}

// fetch legg artikkelen paa disken, um han ikkje ligg der.
func (a article) fetch(ctx context.Context) error {
	release, err := articleShare.take(ctx, a.String())
	if err != nil {
		return err
	}
	defer release()
	if a.file() == "" {
		return fmt.Errorf("uhøvelegt artikkelnummer %q", a.id)
	}
	if finstFil(a.file()) {
		return nil
	}
	if err := articlePace.wait(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		articleURL+a.book+"/query?id="+url.QueryEscape(a.id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", safariName)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,"+
		"application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "da")
	resp, err := articleClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || !isArticle(raw) {
		// Ei utfordring eller ei feilsida: ho skal ikkje liggja her
		// som svaret, og daa skal me ikkje halda fram med aa spyrja.
		if m := merketI(ctx); m != nil {
			m.skort.Store(true)
		}
		articlePace.rest(articleRest)
		return fmt.Errorf("%s svara %s utan nokon artikkel", a,
			resp.Status)
	}
	osSkriv(a.file(), raw)
	return nil
}

// isArticle segjer um sida er ein artikkel, eller at han ikkje finst.
func isArticle(raw []byte) bool {
	s := string(raw)
	return strings.Contains(s, `<span class="ar"`) ||
		strings.Contains(s, `<div class="article"`) ||
		strings.Contains(s, `class="nomatch"`)
}

// pace held gap millom spursmaali i snitt. Eit ord stend helst i baae
// bøkene, og tidt som tvo ord, so dei burst fyrste ventar ikkje.
type pace struct {
	gap   time.Duration
	burst int
	sync.Mutex
	next, quiet time.Time
}

func (p *pace) wait(ctx context.Context) error {
	p.Lock()
	now := time.Now()
	if p.next.Before(now) {
		p.next = now
	}
	at := p.next.Add(-p.gap * time.Duration(p.burst-1))
	// Rekk me det ikkje, lyt køen taka ordet. Gjekk tidi ut medan me
	// venta paa oss sjølve, saag det ut som tenaren var burte.
	end, limited := ctx.Deadline()
	if now.Before(p.quiet) || limited && end.Before(at.Add(p.gap)) {
		p.Unlock()
		if m := merketI(ctx); m != nil {
			m.skort.Store(true)
		}
		return errQuiet
	}
	p.next = p.next.Add(p.gap)
	p.Unlock()
	t := time.NewTimer(time.Until(at))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *pace) rest(d time.Duration) {
	p.Lock()
	p.quiet = time.Now().Add(d)
	p.Unlock()
}

// ---- kven som fær henta ----

type (
	cachedOnlyKey struct{}
	wholeBookKey  struct{}
)

// cachedOnly er for uppslag som ikkje skal henta artiklar: norske bøker
// lesaren tek med, og -utan-nett.
func cachedOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, cachedOnlyKey{}, true)
}

// forWholeBook er for ordi i ei dansk bok lesaren tek med. Ingen ventar
// paa deim, so artiklane stend sist i køen.
func forWholeBook(ctx context.Context) context.Context {
	return context.WithValue(ctx, wholeBookKey{}, true)
}

// articlesParam er articles=0 eller =later i spursmaalet fraa lesaren.
func articlesParam(ctx context.Context, q url.Values) context.Context {
	if q.Get("articles") == "0" || q.Get("utan-nett") != "" {
		return cachedOnly(ctx)
	}
	if q.Get("articles") == "later" {
		return forWholeBook(ctx)
	}
	return ctx
}

// laterArticles er køen. page er sann paa kvart ord: han skal ikkje
// sorterast, slik titlane hjaa Wiktionary vert.
var laterArticles = &laterQueue{pause: articlePause, rest: articleRest,
	tappedPause: articleGap,
	wake:        make(chan struct{}, 1),
	get: func(ctx context.Context, w laterWord) error {
		return parseArticle(w.word).fetch(ctx)
	},
	have: articleHave}

// articleHave segjer um eit ord i køen fraa sist ikkje skal hentast: det er
// gjort alt, eller ingen hev trykt paa det.
func articleHave(w laterWord) bool {
	return w.prefetch || finstFil(parseArticle(w.word).file())
}

// readArticles gjev tydingane i dei artiklane som ligg paa disken, og
// hentar fyrst dei som vantar. late er sann naar ein framleis vantar og
// kann koma sidan.
func readArticles(ctx context.Context, all []article) (
	senses map[article][]sense, late bool) {
	senses = map[article][]sense{}
	missing := func() (ut []article) {
		for _, a := range all {
			if _, done := senses[a]; done {
				continue
			}
			if s, ok := a.cached(); ok {
				senses[a] = s
			} else {
				ut = append(ut, a)
			}
		}
		return ut
	}
	left := missing()
	if only, _ := ctx.Value(cachedOnlyKey{}).(bool); only {
		return senses, false
	}
	ahead, _ := ctx.Value(prefetchKey{}).(bool)
	book, _ := ctx.Value(wholeBookKey{}).(bool)
	if !ahead && !book && len(left) > 0 {
		limit := nettfrist
		if end, ok := ctx.Deadline(); ok {
			// Grunnformene skal hava tid etterpaa.
			if half := time.Until(end) / 2; half < limit {
				limit = half
			}
		}
		_, _ = spyrNett(ctx, vakt, "ordnet", limit,
			func(ctx context.Context) (struct{}, error) {
				return struct{}{}, fetchAll(ctx, left)
			})
		left = missing()
	}
	if ahead && !book {
		return senses, len(left) > 0 // eit trykk hentar deim
	}
	for _, a := range left {
		laterArticles.add(ctx, laterWord{word: a.String(), page: true,
			book: book})
	}
	return senses, len(left) > 0
}

// fetchAll hentar artiklane i rekkja, dei fraa Den Danske Ordbog fyrst.
func fetchAll(ctx context.Context, all []article) error {
	for _, a := range all {
		if err := a.fetch(ctx); err != nil {
			return err
		}
	}
	return nil
}
