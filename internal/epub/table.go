package epub

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// storstCelle er so mange teikn det kann standa i ei ruta fyrr
// tabellen helst er til for aa setja sida, og ikkje for tal.
const storstCelle = 1200

// rader gjev radene i tabellen, og ikkje dei i ein tabell inni honom.
func rader(tab *html.Node) (ut []*html.Node) {
	var gaa func(*html.Node)
	gaa = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.DataAtom {
			case atom.Tr:
				ut = append(ut, c)
			case atom.Thead, atom.Tbody, atom.Tfoot:
				gaa(c)
			}
		}
	}
	gaa(tab)
	return ut
}

func celler(tr *html.Node) (ut []*html.Node) {
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom == atom.Td || c.DataAtom == atom.Th {
			ut = append(ut, c)
		}
	}
	return ut
}

// oppsett segjer um tabellen berre er ei ramma: éi spalta, eller
// ruter med heile sidor i. Daa er innhaldet vanleg tekst.
func oppsett(rad []*html.Node) bool {
	breidd := 0
	for _, tr := range rad {
		cc := celler(tr)
		breidd = max(breidd, len(cc))
		for _, c := range cc {
			for _, a := range []atom.Atom{atom.Table,
				atom.H1, atom.H2, atom.H3} {
				if finn(c, a) != nil {
					return true
				}
			}
			if len(tekstAv(c)) > storstCelle {
				return true
			}
		}
	}
	return breidd < 2
}

func (s *setjar) tabell(n *html.Node, inn bool) {
	s.slutt()
	rad := rader(n)
	tittel := finn(n, atom.Caption)
	if oppsett(rad) {
		if tittel != nil {
			s.behaldar(tittel, inn)
			s.slutt()
		}
		for _, tr := range rad {
			for _, c := range celler(tr) {
				s.behaldar(c, inn)
				s.slutt()
			}
		}
		return
	}
	b := s.ny("table", "", inn)
	if tittel != nil {
		b.legg(s.flatt(tittel))
	}
	for _, tr := range rad {
		var ut []bok.Celle
		tom := true
		for _, c := range celler(tr) {
			celle := bok.Celle{Bitar: bok.Reins(s.flatt(c)),
				Hovud: c.DataAtom == atom.Th,
				Spenn: spenn(c, "colspan"),
				Ned:   spenn(c, "rowspan")}
			tom = tom && len(celle.Bitar) == 0
			ut = append(ut, celle)
		}
		if !tom {
			b.rader = append(b.rader, ut)
		}
	}
	s.slutt()
}

// spenn er colspan eller rowspan, og 0 naar ruta berre fyller si eigi.
func spenn(n *html.Node, namn string) int {
	t, err := strconv.Atoi(strings.TrimSpace(attr(n, namn)))
	if err != nil || t < 2 {
		return 0
	}
	return min(t, 100)
}

// figur set eit <figure>: bileti kvar for seg, og teksten under det
// siste. Er det ein tabell eller lang tekst der, er det ei vanleg ramma.
func (s *setjar) figur(n *html.Node, inn bool) {
	s.slutt()
	const storstTekst = 1500
	if finn(n, atom.Table) != nil || finn(n, atom.Pre) != nil ||
		len(tekstAv(n)) > storstTekst {
		s.behaldar(n, inn)
		s.slutt()
		return
	}
	var bilete, tekst []bok.Bit
	for _, b := range s.flatt(n) {
		if b.Picture != nil {
			bilete = append(bilete, b)
		} else {
			tekst = append(tekst, b)
		}
	}
	if len(bilete) == 0 {
		s.behaldar(n, inn)
		s.slutt()
		return
	}
	for i, p := range bilete {
		b := s.ny("figure", "", inn)
		b.bilete = p.Picture
		if i == len(bilete)-1 {
			b.legg(tekst)
		}
	}
	s.slutt()
}
