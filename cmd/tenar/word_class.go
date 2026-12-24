package main

// Ordklassa paa staden: «meg» er pronomen, og «på» er helst preposisjon.
// Ordbøkene segjer kva klassor ordet kann vera; internal/tagger segjer
// kva for ei det helst er her. Han berre ordnar det ordbøkene hev, og
// legg aldri noko til.

import (
	"slices"
	"strings"

	"aasen/internal/bok"
	"aasen/internal/tagger"
)

// tavlemaal er kva tavla som gjeld for kvart slag bok. Ibsen og Aasen
// skreiv dansk. Norrønt hev ingi.
var tavlemaal = map[string]string{"ibsen": "da", "aasen": "da",
	"nn": "nn", "nb": "nb"}

// ordstad er kvar i boki eit ord stend: Nr-te gongen det kjem i
// blokki, fraa 0. Sida sender staden og aldri teksten.
type ordstad struct {
	Bok, Maal, Blokk string
	Nr               int
}

// vanlegRekkja er klassone til eit ord slik det plar vera.
func vanlegRekkja(slag, ord string) []string {
	return tagger.For(tavlemaal[slag]).Vanleg(ord)
}

// klasserekkja er klassone til ordet, den likaste paa denne staden
// fyrst. Finst ikkje staden, gjeld det vanlege.
func (b *Bibliotek) klasserekkja(ord string, s ordstad,
	side Ordside) []string {
	slag := b.bokslag(s.Bok, s.Maal)
	t := tagger.For(tavlemaal[slag])
	if t == nil {
		return nil
	}
	if setning, i := b.setning(ord, s); i >= 0 {
		var tilbod []string
		for _, p := range side.alleKlassor() {
			tilbod = append(tilbod, p.Klassa)
		}
		r := t.Les(setning, i, tilbod)
		if slag == "ibsen" {
			r = b.danishOrder(r, tilbod, setning, i, s.Bok)
		}
		return r
	}
	return t.Vanleg(rettOrd(ord))
}

// setning gjev setningi ordet stend i, og kva nummer ordet hev der, og
// -1 naar det ikkje finst.
func (b *Bibliotek) setning(ord string, s ordstad) ([]string, int) {
	stad, ok := b.findBlock(s.Bok, s.Blokk)
	if !ok || s.Nr < 0 {
		return nil, -1
	}
	m := b.model(s.Bok)
	var tekst strings.Builder
	nr := s.Nr
	for _, bl := range strofa(m, m.Delar[stad.Del].Blokker, stad.Bl,
		s.Maal) {
		// Utanfor eit strofepar er linone fyre med no.
		if bl == stad.Bl && (s.Maal == "" || bl.Par == "") {
			nr += talPaa(ord, tekst.String())
		}
		tekst.WriteString(bl.Tekst())
		tekst.WriteString("\n")
	}
	return setningAv(tekst.String(), ord, nr)
}

// talPaa er kor mange gonger ordet stend i teksten.
func talPaa(ord, tekst string) (n int) {
	for _, o := range reOrd.FindAllString(tekst, -1) {
		if o == ord {
			n++
		}
	}
	return n
}

// strofa er det ein lyt lesa i hop: linone i verset, i ei tvimaalt bok
// paa det eine maalet, og elles berre blokki sjølv.
func strofa(m *bok.Bok, alle []*bok.Blokk, bl *bok.Blokk,
	maal string) (ut []*bok.Blokk) {
	if bl.Par != "" && maal != "" {
		for _, x := range alle {
			if x.Par == bl.Par && (x.Maal == maal ||
				x.Maal == "" && m.Maal == maal) {
				ut = append(ut, x)
			}
		}
		return ut
	}
	i := slices.Index(alle, bl)
	if bl.Slag != bok.Vers || i < 0 {
		return []*bok.Blokk{bl}
	}
	fraa, til := i, i+1
	for fraa > 0 && !alle[fraa].Fyrst && alle[fraa-1].Slag == bok.Vers {
		fraa--
	}
	for til < len(alle) && !alle[til].Fyrst && alle[til].Slag == bok.Vers {
		til++
	}
	return alle[fraa:til]
}

// setningAv deler teksten i ord og teikn og gjev setningi med ord nummer
// nr av denne forma. Eit linebrot er ikkje slutten paa ei setning: han
// kann ganga yver fleire verslinor.
func setningAv(tekst, ord string, nr int) ([]string, int) {
	var ut []string
	funne, fyrr := -1, 0
	teikn := func(s string) (slutt bool) {
		for _, r := range s {
			switch r {
			case ' ', '\t', '\u00a0':
				continue
			case '\n':
				ut = append(ut, "\n")
				continue
			}
			ut = append(ut, string(r))
			slutt = slutt || strings.ContainsRune(".!?;:", r)
		}
		return slutt
	}
	for _, p := range reOrd.FindAllStringIndex(tekst, -1) {
		if teikn(tekst[fyrr:p[0]]) {
			if funne >= 0 {
				return ut, funne
			}
			ut = nil
		}
		o := tekst[p[0]:p[1]]
		fyrr = p[1]
		if o == ord {
			if nr == 0 {
				funne = len(ut)
			}
			nr--
		}
		ut = append(ut, strings.ReplaceAll(o, "ſ", "s"))
	}
	teikn(tekst[fyrr:])
	return ut, funne
}

// ordnaPlator set platone i den rekkja klassone hev. Ei klassa som ikkje
// er i rekkja, kjem etter dei som er det, slik ordbøkene hadde henne.
func ordnaPlator(pl []Ordplate, rekkja []string) {
	plass := func(p Ordplate) int {
		if i := slices.Index(rekkja, p.Klassa); i >= 0 {
			return i
		}
		return len(rekkja)
	}
	slices.SortStableFunc(pl, func(a, b Ordplate) int {
		return plass(a) - plass(b)
	})
}
