package main

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Kva slag feil det ser ut til aa vera.
const (
	kindSwap    = "swap"    // «benne» for «henne»
	kindSpace   = "space"   // «igaten» for «i gaten»
	kindHyphen  = "hyphen"  // «vi-ste» for «viste»
	kindContext = "context" // eit ord som finst, men som ikkje høver
)

// finding er éin stad der det truleg er feil i skanningi.
type finding struct {
	Book, Block   string
	Kind          string
	Word, Fix     string
	Nth           int  // kva for ein av dei like ordi i blokki, fraa 1
	Sure          bool // teksten elles stydjer rettingi
	Before, After string
}

// swaps er bokstavar ei skanning tek for kvarandre. Dei fyrste er dei
// vanlege; dei andre er henta or rettingane av skanningane fraa nb.no.
var swaps = [][2]string{
	{"h", "b"}, {"rn", "m"}, {"cl", "d"}, {"li", "h"},
	{"i", "l"}, {"f", "t"}, {"c", "e"}, {"n", "h"}, {"1", "l"},
	{"0", "o"}, {"ii", "u"}, {"vv", "w"}, {"nl", "m"},
	{"a", "å"},
}

// checker veit kva ord som finst, og kva ord som plar standa i hop.
type checker struct {
	lists map[string]words // etter maalet
	one   map[string]map[string]int
	two   map[string]map[[2]string]int
	in    map[string]map[string]int // kor mange bøker ordet er i
	total map[string]int
}

func newChecker(lists map[string]words, books []*book) *checker {
	c := &checker{lists: lists, one: map[string]map[string]int{},
		two: map[string]map[[2]string]int{},
		in:  map[string]map[string]int{}, total: map[string]int{}}
	for _, b := range books {
		seen := map[string]bool{}
		for _, bl := range b.blocks {
			l := bl.lang
			if c.one[l] == nil {
				c.one[l] = map[string]int{}
				c.in[l] = map[string]int{}
				c.two[l] = map[[2]string]int{}
			}
			for i, t := range bl.toks {
				c.one[l][t.lower]++
				c.total[l]++
				if !seen[t.lower] {
					seen[t.lower] = true
					c.in[l][t.lower]++
				}
				if n := bl.next(i, 1); n != "" {
					c.two[l][[2]string{t.lower, n}]++
				}
			}
		}
	}
	return c
}

// real segjer um ordet finst: i ordlista paa maalet, eller i minst tri
// av bøkene. Ein skannefeil kjem sjeldan att i tri bøker.
func (c *checker) real(lang, w string) bool {
	return c.lists[lang][w] || c.in[lang][w] >= 3
}

// foreign segjer um ordet finst i eit anna maal.
func (c *checker) foreign(w string) bool {
	for _, l := range c.lists {
		if l[w] {
			return true
		}
	}
	return false
}

// swapped er alt ordet kann verta naar éin stad vert bytt.
func swapped(w string) (ut []string) {
	try := func(from, to string) {
		for i := 0; i < len(w); i++ {
			if strings.HasPrefix(w[i:], from) {
				ut = append(ut, w[:i]+to+w[i+len(from):])
			}
		}
	}
	for _, s := range swaps {
		try(s[0], s[1])
		try(s[1], s[0])
	}
	return ut
}

// fits er kor ofte w stend attmed dei same ordi andre stader.
func (c *checker) fits(lang string, bl block, i int, w string) int {
	n := 0
	for _, p := range [][2]string{{bl.next(i, -1), w},
		{w, bl.next(i, 1)}} {
		if p[0] != "" && p[1] != "" {
			n += c.two[lang][p]
		}
	}
	return n
}

// check gjeng gjenom ei bok.
func (c *checker) check(b *book) (ut []finding) {
	own := map[string]int{}  // kor ofte forma stend i boki
	name := map[string]int{} // og kor ofte med stor bokstav midt i setning
	for _, bl := range b.blocks {
		for _, t := range bl.toks {
			own[t.lower]++
			if t.capital() && !t.start {
				name[t.lower]++
			}
		}
	}
	for _, bl := range b.blocks {
		if c.lists[bl.lang] == nil {
			continue // eit maal me ikkje hev ordlista til
		}
		nth := map[string]int{}
		for i, t := range bl.toks {
			nth[t.word]++
			if name[t.lower] > 0 && t.word[0] != 'I' ||
				!hasLower(t.word) {
				continue
			}
			f := c.look(bl.lang, bl, i, own)
			if f == nil {
				continue
			}
			f.Book, f.Block, f.Word, f.Nth = b.Id, bl.id, t.word,
				nth[t.word]
			f.Fix = likeCase(t, f.Fix)
			f.Before, f.After = around(bl.text, t.from, t.to)
			ut = append(ut, *f)
		}
	}
	trust(ut)
	return ut
}

// trust: hev boki mange sikre «igaten», er dei usikre av same slaget ogso
// feil.
func trust(ff []finding) {
	i := func(f finding) bool {
		return f.Kind == kindSpace &&
			strings.HasPrefix(strings.ToLower(f.Fix), "i ")
	}
	n := 0
	for _, f := range ff {
		if i(f) && f.Sure {
			n++
		}
	}
	for j := range ff {
		ff[j].Sure = ff[j].Sure || n >= 20 && i(ff[j])
	}
}

func hasUpper(w string) bool {
	return strings.IndexFunc(w, unicode.IsUpper) >= 0
}

func hasLower(w string) bool {
	return strings.IndexFunc(w, unicode.IsLower) >= 0
}

// look prøver eitt ord.
func (c *checker) look(lang string, bl block, i int,
	own map[string]int) *finding {
	t := bl.toks[i]
	if len([]rune(t.lower)) < 3 {
		return nil
	}
	if strings.Contains(t.lower, "-") {
		return c.hyphen(lang, t)
	}
	if c.real(lang, t.lower) {
		return c.context(lang, bl, i)
	}
	if c.foreign(t.lower) {
		return nil
	}
	// Det likaste er det som høver med grannane, og so det vanlegaste.
	best, fit, often := "", -1, -1
	for _, w := range swapped(t.lower) {
		if len([]rune(w)) < 2 || !c.real(lang, w) {
			continue
		}
		n, o := c.fits(lang, bl, i, w), c.one[lang][w]
		if n > fit || n == fit && o > often {
			best, fit, often = w, n, o
		}
	}
	if s := c.space(lang, t.word); s != nil && (best == "" ||
		s.Sure && fit < 1) {
		return s
	}
	if best == "" {
		return nil
	}
	return &finding{Kind: kindSwap, Fix: best,
		Sure: fit > 0 || often >= 20 && own[t.lower] == 1}
}

// little er ordi som oftast misser mellomromet sitt. I ei samansetjing
// er dei sjeldan det fyrste leddet utan at ordlista hev henne.
var little = func() words {
	ut := words{}
	for _, w := range strings.Fields(`i å og at av på til for med om en ei
		et eit er var har den det de dei jeg eg du han hun ho vi som så
		men ikke ikkje meg deg seg sin fra frå hva kva no nå da då ved
		der her and the of to in it is was he she they a that with on
		at for`) {
		ut[w] = true
	}
	return ut
}()

// old er ord som eldre rettskriving gjerne skreiv i hop med det neste:
// «derute», «paany», «tilsist». Dei kann vera forfattaren sine.
var old = func() words {
	ut := words{}
	for _, w := range strings.Fields(`der her på til om for nå å så nær
		nære at`) {
		ut[w] = true
	}
	return ut
}()

// space leitar etter tvo ord som hev runne i hop.
func (c *checker) space(lang, word string) *finding {
	w := strings.ToLower(word)
	if g := strings.TrimSuffix(w, "s"); g != w && c.real(lang, g) {
		return nil // ei vanleg eigeform
	}
	best, most, sure := "", 0, false
	loose := ""
	for i := range w {
		if i == 0 {
			continue
		}
		a, b := w[:i], w[i:]
		if !little[a] && !little[b] || !c.real(lang, a) ||
			!c.real(lang, b) || len(b) < 2 ||
			a != "i" && hasUpper(word[1:]) {
			continue
		}
		if n := c.two[lang][[2]string{a, b}]; n > most {
			best, most = a+" "+b, n
			sure = !old[a] && (len([]rune(b)) > 2 || little[a])
		}
		if little[a] && len([]rune(b)) > 3 &&
			(a == "i" || c.one[lang][b] >= 5) {
			loose = cmp.Or(loose, a+" "+b)
		}
	}
	if best == "" && loose == "" {
		return nil
	}
	return &finding{Kind: kindSpace, Fix: cmp.Or(best, loose),
		Sure: sure}
}

// hyphen leitar etter ein bindestrek som er att fraa linebrotet i boki.
// Han er sikker naar han kløyver midt i eit ord («nota-ter»); stend han
// millom tvo ord, kann forfattaren ha meint det so.
func (c *checker) hyphen(lang string, t token) *finding {
	joined := strings.ReplaceAll(t.lower, "-", "")
	if strings.Count(t.lower, "-") != 1 || !c.real(lang, joined) ||
		c.lists[lang][t.lower] || c.one[lang][t.lower] > 1 {
		return nil
	}
	a, b, _ := strings.Cut(t.word, "-")
	if r := []rune(b); a == "" || b == "" || unicode.IsUpper(r[0]) ||
		unicode.IsDigit(r[0]) {
		return nil
	}
	return &finding{Kind: kindHyphen, Fix: joined,
		Sure: !c.part(lang, a) || !c.part(lang, b)}
}

// part segjer um w kann vera eit ledd i ei samansetjing: eit ord, eller eit
// ord med bindebokstaven s («arbeids-»).
func (c *checker) part(lang, w string) bool {
	w = strings.ToLower(w)
	return c.real(lang, w) || c.real(lang, strings.TrimSuffix(w, "s"))
}

// context prøver eit ord som finst. Det er berre mistenkt naar det er
// sjeldsynt og aldri stend attmed desse grannane elles, medan det liknande
// ordet er mykje vanlegare og plar standa der: attmed baae grannane, eller
// jamt attmed den eine.
func (c *checker) context(lang string, bl block, i int) *finding {
	t := bl.toks[i]
	rare := c.one[lang][t.lower]
	if s := c.apart(lang, t.lower, rare); s != nil {
		return s
	}
	if rare*20000 > c.total[lang]+100000 || // ein av 20 000
		c.fits(lang, bl, i, t.lower) > 2 {
		return nil
	}
	a, z := bl.next(i, -1), bl.next(i, 1)
	best, most, both := "", 1, false
	for _, w := range swapped(t.lower) {
		if !c.lists[lang][w] || c.one[lang][w] < 20*rare {
			continue
		}
		two := c.two[lang][[2]string{a, w}] > 0 &&
			c.two[lang][[2]string{w, z}] > 0
		if n := c.fits(lang, bl, i, w); n > most && (two || rare < 10) {
			best, most, both = w, n, two
		}
	}
	if best == "" {
		return nil
	}
	return &finding{Kind: kindContext, Fix: best,
		Sure: both && most > 2 || most >= 5}
}

// apart prøver um eit ord er «i» og eit ord til: «iden» for «i den». Det
// lyt vera mest berre i denne boki; der kann det henda mange gonger. Um
// det er sikkert, avgjer trust.
func (c *checker) apart(lang, w string, rare int) *finding {
	b, ok := strings.CutPrefix(w, "i")
	if !ok || c.in[lang][w] > 2 ||
		c.two[lang][[2]string{"i", b}] < 20*rare {
		return nil
	}
	return &finding{Kind: kindSpace, Fix: "i " + b}
}

// likeCase gjev rettingi stor bokstav naar ordet hev det.
func likeCase(t token, fix string) string {
	if !t.capital() || !t.start && strings.HasPrefix(t.word, "I") {
		return fix
	}
	r := []rune(fix)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// around er teksten kring ordet.
func around(text string, from, to int) (string, string) {
	const wide = 42
	a, z := []rune(text[:from]), []rune(text[to:])
	return string(a[max(0, len(a)-wide):]), string(z[:min(len(z), wide)])
}

// order set dei sikre fyrst, og so etter slaget og ordet.
func order(ff []finding) {
	slices.SortStableFunc(ff, func(a, b finding) int {
		if a.Sure != b.Sure {
			if a.Sure {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(a.Kind, b.Kind),
			strings.Compare(a.Word, b.Word))
	})
}
