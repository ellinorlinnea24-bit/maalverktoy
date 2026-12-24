package epub

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Kvart forlag kallar verslinene noko eige (vers, b1f, l, line …), so
// klassane seier lite. Det som held, er forma: ein klasse som kjem
// mange gonger, og som nesten berre ber stutte liner, er vers.
const (
	versLina  = 70 // teikn; lengre enn dette er prosa
	versTal   = 8  // so mange liner fyrr me trur det er eit dikt
	versDel   = 85 // prosent av linene som maa vera stutte
	notemerke = `^[\s\[\(]*[0-9*†a-z]{1,3}[\]\)]?\s*$`
)

var erNotemerke = regexp.MustCompile(notemerke)

// blokk er ei blokk i satsen fyrr ho vert skriven ut.
type blokk struct {
	slag   string // p, h2, h3, hr
	klasse string // klassen i kjelda, til versgjetinga
	inn    bool   // i eit sitat (blockquote)
	bitar  []bok.Bit
	tekst  strings.Builder
	ut     *bok.Blokk // blokka i modellen, nil naar ho ikkje er med
}

// kapittel gjer eit XHTML-dokument til flat sats.
func kapittel(raatt []byte) Kapittel {
	rot, err := html.Parse(strings.NewReader(string(raatt)))
	if err != nil {
		return Kapittel{}
	}
	s := &setjar{}
	if body := finn(rot, atom.Body); body != nil {
		s.behaldar(body, false)
	}
	s.slutt()

	vers, kropp := versklassar(s.blokker)
	kven := talarklassar(s.blokker, vers)
	var ut []*bok.Blokk
	var tekst strings.Builder
	var tittel string
	legg := func(b *blokk, slag string) *bok.Blokk {
		b.ut = &bok.Blokk{Slag: slag, Inn: b.inn,
			Bitar: bok.Reins(b.bitar)}
		ut = append(ut, b.ut)
		return b.ut
	}
	førre := ""
	for _, b := range s.blokker {
		t := rein(b.tekst.String())
		if b.slag == "hr" {
			legg(b, bok.Skil)
			continue
		}
		if t == "" {
			continue
		}
		if tittel == "" && (b.slag == "h2" || b.slag == "h3") {
			tittel = t
		}
		var no string // versklassen til denne lina
		switch {
		case b.slag == "h2":
			legg(b, bok.Yverskrift).Nivaa = 2
		case b.slag == "h3":
			legg(b, bok.Yverskrift).Nivaa = 3
		case kven[b.klasse]:
			legg(b, bok.Talar)
		case vers[b.klasse]:
			no = b.klasse
			// Ein sjeldnare versklasse etter ei anna line er fyrste
			// lina i ei ny strofe (Edda: verse1 fyre verse).
			legg(b, bok.Vers).Fyrst = no != kropp && førre != ""
		default:
			legg(b, bok.Avsnitt)
		}
		førre = no
		tekst.WriteString(t)
		tekst.WriteString("\n")
	}
	bitar, maal := parvis(s.blokker, vers)
	return Kapittel{
		Tittel:  tittel,
		Blokker: ut,
		Tekst:   strings.TrimSpace(tekst.String()),
		Bitar:   bitar,
		Maal:    maal,
	}
}

// versklassar gjev versklassane, og den som er flest av (kroppen).
func versklassar(bb []*blokk) (map[string]bool, string) {
	tal, stutte := map[string]int{}, map[string]int{}
	for _, b := range bb {
		if b.slag != "p" || b.klasse == "" {
			continue
		}
		tal[b.klasse]++
		n := len([]rune(rein(b.tekst.String())))
		if n > 0 && n <= versLina {
			stutte[b.klasse]++
		}
	}
	ut := map[string]bool{}
	kropp, mest := "", 0
	for k, n := range tal {
		if n >= versTal && stutte[k]*100 >= n*versDel {
			ut[k] = true
			if n > mest || (n == mest && k < kropp) {
				kropp, mest = k, n
			}
		}
	}
	return ut, kropp
}

// talarklassar finn klassane som ber namnet paa den som talar i eit
// skodespel. Forma røper dei: stutte liner som aldri stend tvo i rad,
// og der minst tvo namn kjem att og att. Det som stend i parentes
// («(hviskende)»), høyrer ikkje til namnet.
func talarklassar(bb []*blokk, vers map[string]bool) map[string]bool {
	ut, namn := map[string]bool{}, map[string]map[string]int{}
	tal, førre := map[string]int{}, ""
	rad := map[string]bool{}
	for _, b := range bb {
		t := rein(b.tekst.String())
		if t == "" {
			continue
		}
		k := b.klasse
		if b.slag != "p" || !vers[k] {
			førre = ""
			continue
		}
		if k == førre {
			rad[k] = true
		}
		førre = k
		t, _, _ = strings.Cut(t, "(")
		if namn[k] == nil {
			namn[k] = map[string]int{}
		}
		namn[k][strings.TrimRight(t, " .,:")]++
		tal[k]++
	}
	for k, n := range tal {
		if m := len(namn[k]); !rad[k] && m > 1 && m*3 <= n {
			ut[k] = true
		}
	}
	return ut
}

func finn(n *html.Node, a atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := finn(c, a); f != nil {
			return f
		}
	}
	return nil
}

// har seier um klassen k ber eitt av orda.
func har(k string, ord ...string) bool {
	for _, o := range ord {
		if strings.Contains(k, o) {
			return true
		}
	}
	return false
}

// setjar gjeng gjenom treet og samlar blokkene.
type setjar struct {
	blokker []*blokk
	no      *blokk  // blokka me skriv i, eller nil
	merk    bok.Bit // merkingi teksten hev no
}

func (s *setjar) ny(slag, klasse string, inn bool) *blokk {
	s.slutt()
	b := &blokk{slag: slag, klasse: klasse, inn: inn}
	s.blokker = append(s.blokker, b)
	s.no = b
	return b
}

func (s *setjar) slutt() { s.no = nil }

// open gjev blokka laus tekst skal i; finst ingi, vert det eit avsnitt.
func (s *setjar) open(inn bool) *blokk {
	if s.no == nil {
		return s.ny("p", "", inn)
	}
	return s.no
}

// burt er det som ikkje høyrer til teksten.
func burt(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Img, atom.Svg, atom.Figure,
		atom.Table, atom.Nav, atom.Aside, atom.Head, atom.Math:
		return true
	}
	k := strings.ToLower(attr(n, "class") + " " + attr(n, "type"))
	return har(k, "footnote", "endnote", "pagebreak")
}

// avsnittslag: sume forlag set kapitteltittelen i eit vanleg avsnitt
// og let klassen segja at det er ein tittel (Edda: chaptitle, og
// chapauthor um undertittelen).
func avsnittslag(n *html.Node) string {
	k := strings.ToLower(attr(n, "class"))
	switch {
	case har(k, "chaptitle", "chapter-title", "kapitteltittel"):
		return "h2"
	case har(k, "chapauthor", "chapsubtitle"):
		return "h3"
	}
	return "p"
}

// behaldar set innhaldet i ein behaldar (body, div, section …).
func (s *setjar) behaldar(n *html.Node, inn bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			if strings.TrimSpace(c.Data) != "" {
				s.tekstbit(s.open(inn), c.Data)
			}
			continue
		case html.ElementNode:
		default:
			continue
		}
		if burt(c) {
			continue
		}
		switch c.DataAtom {
		case atom.P, atom.Li, atom.Dd, atom.Dt, atom.Pre:
			s.inline(c, s.ny(avsnittslag(c), attr(c, "class"), inn))
			s.slutt()
		case atom.H1, atom.H2:
			s.inline(c, s.ny("h2", "", inn))
			s.slutt()
		case atom.H3, atom.H4, atom.H5, atom.H6:
			s.inline(c, s.ny("h3", "", inn))
			s.slutt()
		case atom.Hr:
			s.ny("hr", "", inn)
			s.slutt()
		case atom.Blockquote:
			s.slutt()
			s.behaldar(c, true)
			s.slutt()
		case atom.Br:
			if s.no != nil {
				s.brot(s.no)
			}
		case atom.Div, atom.Section, atom.Article, atom.Header,
			atom.Footer, atom.Main, atom.Ul, atom.Ol, atom.Dl,
			atom.Body, atom.Center:
			s.slutt()
			s.behaldar(c, inn)
			s.slutt()
		default:
			s.inline(c, s.open(inn))
		}
	}
}

// Eit linebrot i kjelda er berre eit mellomrom; «\n» i modellen er <br>.
var tilRom = strings.NewReplacer("\r\n", " ", "\n", " ")

func (s *setjar) tekstbit(b *blokk, t string) {
	bit := s.merk
	bit.T = tilRom.Replace(t)
	b.bitar = append(b.bitar, bit)
	b.tekst.WriteString(t)
}

func (s *setjar) brot(b *blokk) {
	bit := s.merk
	bit.T = "\n"
	b.bitar = append(b.bitar, bit)
	b.tekst.WriteString(" ")
}

// rundt set det som stend i c, med merkingi sett sann.
func (s *setjar) rundt(c *html.Node, b *blokk, merk *bool) {
	fyrr := *merk
	*merk = true
	s.inline(c, b)
	*merk = fyrr
}

// notetilvising er eit lite merke som peikar paa ei note. Noti sjølv
// er burte (burt), so merket skal burt med.
func notetilvising(c *html.Node, k string) bool {
	if har(k, "fotnote", "noteref") {
		return true
	}
	if c.DataAtom != atom.A && c.DataAtom != atom.Sup {
		return false
	}
	if c.DataAtom == atom.Sup && finn(c, atom.A) == nil {
		return false
	}
	return erNotemerke.MatchString(tekstAv(c))
}

// inline skriv innhaldet i n inn i b, med enkel utheving.
func (s *setjar) inline(n *html.Node, b *blokk) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			s.tekstbit(b, c.Data)
			continue
		case html.ElementNode:
		default:
			continue
		}
		if burt(c) {
			continue
		}
		k := strings.ToLower(attr(c, "class"))
		a := c.DataAtom
		switch {
		case a == atom.Br:
			s.brot(b)
		case notetilvising(c, k):
		case a == atom.Em || a == atom.I || har(k, "kursiv", "italic"):
			s.rundt(c, b, &s.merk.Kursiv)
		case a == atom.Strong || a == atom.B || har(k, "bold", "fet"):
			s.rundt(c, b, &s.merk.Feit)
		case a == atom.Sup:
			s.rundt(c, b, &s.merk.Heva)
		case a == atom.Sub:
			s.rundt(c, b, &s.merk.Senka)
		case har(k, "smallcap", "kapit"):
			s.rundt(c, b, &s.merk.Kapiteel)
		default:
			s.inline(c, b)
		}
	}
}
