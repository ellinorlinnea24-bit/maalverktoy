package main

// Bokryggen: kvar tittelen vert broten, kor stor skrifti er, og kor
// breid ryggen lyt vera til det. Alt vert rekna her, so hylla stend
// ferdig utan at noko lyt maalast i nettlesaren.

import (
	"math"
	"strings"
	"unicode"
)

// rygg er ei bok slik ho stend paa ei viss hylla.
type rygg struct {
	Tittel    []string // ei line eller fleire
	Forfattar []string // tom naar han stend yver hylla
	Grad      int      // px
	Breidd    int      // px
	Bokstav   string   // fyrste boki paa ein ny bokstav
}

// ryggrom er lengdi skrifti hev paa ryggen, i pikslar: hogdi i
// stilarket (--h), utan aaret og lufti.
const ryggrom = 166

const forfattargrad = 13

// Gradane ein tittel kann hava, i pikslar. Heller tvo linor enn mindre
// skrift.
var (
	einline  = []int{17, 16, 15}
	fleirlin = []int{15, 14, 13}
)

// nyRygg set boki paa ei hylla. medForf: namnet lyt standa paa ryggen.
func nyRygg(bk *hyllebok, medForf bool) rygg {
	var r rygg
	r.Tittel, r.Grad = bryt(ryggtittel(bk.Tittel))
	b := 13 + float64(len(r.Tittel)*r.Grad)*1.12
	if medForf && bk.Forfattar != "" {
		r.Forfattar = linor(strings.Fields(bk.Forfattar), forfattargrad)
		b += float64(len(r.Forfattar)*forfattargrad)*1.12 + 2
	}
	r.Breidd = max(bk.Breidd(), int(math.Ceil(b)))
	return r
}

// ryggtittel er tittelen utan det som stend etter kolon eller i klamme.
// Heile tittelen stend i lista og inne i boki.
func ryggtittel(s string) string {
	ut := s
	for _, skil := range []string{": ", " ("} {
		ut, _, _ = strings.Cut(ut, skil)
	}
	if len([]rune(ut)) < 3 {
		return s
	}
	return ut
}

// bryt deler tittelen paa so faa linor som raad er, i den største graden
// som gjeng inn. Eit einskilt ord som er for langt, vert sett mindre.
func bryt(s string) (best []string, grad int) {
	for _, g := range einline {
		if lengst([]string{s}, g) <= ryggrom {
			return []string{s}, g
		}
	}
	ord := strings.Fields(s)
	gradar := fleirlin
	if l := lengst(ord, 1); l*forfattargrad > ryggrom {
		gradar = []int{max(1, int(ryggrom/l))}
	}
	for _, g := range gradar {
		if l := linor(ord, g); best == nil || len(l) < len(best) {
			best, grad = l, g
		}
	}
	return best, grad
}

// linor fyller linone med ord, og jamnar deim so den lengste vert so
// stutt som raad med same talet paa linor.
func linor(ord []string, grad int) []string {
	rom := float64(ryggrom) / float64(grad)
	best := fyll(ord, rom)
	for rom -= 0.25; rom > 0; rom -= 0.25 {
		l := fyll(ord, rom)
		if len(l) > len(best) || lengst(l, 1) > lengst(best, 1) {
			break
		}
		best = l
	}
	return best
}

// fyll set ord paa lina til ho er full. rom er i em.
func fyll(ord []string, rom float64) (ut []string) {
	for _, o := range ord {
		n := len(ut) - 1
		if n >= 0 && tekstbreidd(ut[n]+" "+o) <= rom {
			ut[n] += " " + o
		} else {
			ut = append(ut, o)
		}
	}
	return ut
}

func lengst(linor []string, grad int) (px float64) {
	for _, l := range linor {
		px = max(px, tekstbreidd(l)*float64(grad))
	}
	return px
}

// teiknbreidd er kor breide teikni i EB Garamond (500) er, i em, runda
// upp. Dei som ikkje er her, er rekna som vanlege smaa eller store.
var teiknbreidd = func() map[rune]float64 {
	ut := map[rune]float64{}
	for _, k := range []struct {
		em    float64
		teikn string
	}{{0.25, " .,;'"}, {0.33, "ijl:’!-()"}, {0.41, "efrstzéIJ?"},
		{0.49, "acgvxyåS/#"}, {0.65, "æBELPYZ–+"},
		{0.73, "wACKTVÅ"}, {0.81, "m&@"}, {0.89, "H"},
		{0.97, "MWÆ"}} {
		for _, r := range k.teikn {
			ut[r] = k.em
		}
	}
	return ut
}()

// tekstbreidd er lengdi i em. Teikni er runda upp, og i ei heil line gjer
// det kring ein tiandepart; helvti av det er teke av att.
func tekstbreidd(s string) (em float64) {
	for _, r := range s {
		b := teiknbreidd[r]
		switch {
		case b > 0:
		case unicode.IsUpper(r):
			b = 0.81
		default:
			b = 0.57
		}
		em += b
	}
	return em * 0.95
}

// bokstaven er den forfattaren stend under: «Aasen» stend under Å.
func bokstaven(forfattar string) string {
	f := strings.Fields(forfattar)
	if len(f) == 0 {
		return ""
	}
	namn := []rune(strings.ToUpper(f[len(f)-1]))
	if len(namn) > 1 && namn[0] == 'A' && namn[1] == 'A' {
		return "Å"
	}
	return string(namn[0])
}
