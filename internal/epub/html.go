package epub

// HTML-en vert teikna av blokkene i den sams modellen (internal/bok),
// so sida og ein lesar som hentar boki som data, hev same teksten og
// same id-ane.

import (
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"aasen/internal/bok"
)

// Adressone er sette etter sida kapitlet stend paa, /bok/<id>/<nr>: eit
// bilete er «img/<namn>», og ei note i eit anna kapittel er
// «<nr>#<blokk>». So treng satsen ikkje vita kvar tenaren ligg.

// Sats er blokkene, ferdig sette.
func Sats(bb []*bok.Blokk) template.HTML { return teikn(bb) }

func teikn(bb []*bok.Blokk) template.HTML {
	var s strings.Builder
	for _, b := range bb {
		teiknBlokk(&s, b)
	}
	return template.HTML(s.String())
}

func teiknBlokk(s *strings.Builder, b *bok.Blokk) {
	tag, klasse := "p", "tekst"
	switch b.Slag {
	case bok.Skil:
		s.WriteString(`<hr class="skil">` + "\n")
		return
	case bok.Figure:
		teiknFigur(s, b)
		return
	case bok.Tabell:
		teiknTabell(s, b)
		return
	case bok.Note:
		klasse += " note"
	case bok.Yverskrift:
		switch b.Nivaa {
		case 1:
			klasse = "bokbolk"
		case 2, 3:
			tag = "h" + strconv.Itoa(b.Nivaa)
			if reBerreTal.MatchString(b.Tekst()) {
				klasse += " number"
			}
		}
	case bok.Talar:
		klasse += " kven"
	case bok.Code:
		klasse += " code"
		if b.Fyrst {
			klasse += " first"
		}
	case bok.Vers:
		klasse += " vers"
		if b.Fyrst {
			klasse += " strofe"
		}
	}
	if b.Role != "" {
		tag, klasse = "p", "tekst "+string(b.Role)
	}
	s.WriteString("<" + tag)
	attributt(s, "class", klasse+ramma(b))
	attributt(s, "id", b.Id)
	if b.Slag == bok.Note {
		attributt(s, "data-n", b.Nr)
	}
	s.WriteString(">")
	bitar := b.Bitar
	if klasse == "bokbolk" {
		bitar = partNumber(s, bitar)
	}
	teiknBitar(s, bitar)
	s.WriteString("</" + tag + ">\n")
}

// Eit tal hev punktum etter seg eller stend paa si eiga line. «I» i
// «I skogen» er eit ord.
var rePartNumber = regexp.MustCompile(
	`^(?:[IVXLC]+|\d+)(?:\.(?:\s+|$)|[^\S\n]*(?:\n\s*|$))`)

// partNumber skriv talet paa bolken for seg, so det kann standa yver
// namnet som i prenten, og gjev det som er att. Teksten er den same.
func partNumber(s *strings.Builder, bitar []bok.Bit) []bok.Bit {
	var heile strings.Builder
	for _, b := range bitar {
		heile.WriteString(b.T)
	}
	nr := rePartNumber.FindString(heile.String())
	if nr == "" {
		return bitar
	}
	klasse := "part-number"
	if len(nr) < heile.Len() {
		klasse += " named"
	}
	bitar = slices.Clone(bitar)
	for i, n := 0, len(nr); n > 0; i++ {
		k := min(n, len(bitar[i].T))
		bitar[i].T = bitar[i].T[k:]
		n -= k
	}
	s.WriteString("<span")
	attributt(s, "class", klasse)
	s.WriteString(">" + nr + "</span>")
	return bitar
}

// ramma er klassone til ei blokk som stend inn-rykt eller i ei boks.
func ramma(b *bok.Blokk) (ut string) {
	if b.Inn {
		ut += " inn"
	}
	if b.Boks {
		ut += " boks"
		if b.Fyrst && b.Slag != bok.Code {
			ut += " opnar"
		}
	}
	return ut
}

// attributt skriv attributten um han hev noko i seg.
func attributt(s *strings.Builder, namn, verdi string) {
	if verdi != "" {
		s.WriteString(" " + namn + `="` +
			template.HTMLEscapeString(verdi) + `"`)
	}
}

func taltekst(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func teiknBilete(s *strings.Builder, p *bok.Picture, klasse string) {
	s.WriteString("<img")
	attributt(s, "class", klasse)
	attributt(s, "src", "img/"+url.PathEscape(p.Src))
	attributt(s, "width", taltekst(p.Width))
	attributt(s, "height", taltekst(p.Height))
	s.WriteString(` alt="` + template.HTMLEscapeString(p.Alt) +
		`" loading="lazy">`)
}

// Teksten under eit bilete og i ei ruta segjer sjølv kva blokk han
// høyrer til (data-b), slik uppslaget og korti treng det.
func teiknFigur(s *strings.Builder, b *bok.Blokk) {
	s.WriteString("<figure")
	attributt(s, "class", strings.TrimSpace(string(b.Role)+ramma(b)))
	attributt(s, "id", b.Id)
	s.WriteString(">")
	if b.Picture != nil {
		teiknBilete(s, b.Picture, "")
	}
	if len(b.Bitar) > 0 {
		s.WriteString(`<figcaption class="tekst"`)
		attributt(s, "data-b", b.Id)
		s.WriteString(">")
		teiknBitar(s, b.Bitar)
		s.WriteString("</figcaption>")
	}
	s.WriteString("</figure>\n")
}

func teiknTabell(s *strings.Builder, b *bok.Blokk) {
	s.WriteString("<div")
	attributt(s, "class", "tabell"+ramma(b))
	attributt(s, "id", b.Id)
	s.WriteString("><table>")
	if len(b.Bitar) > 0 {
		s.WriteString(`<caption class="tekst"`)
		attributt(s, "data-b", b.Id)
		s.WriteString(">")
		teiknBitar(s, b.Bitar)
		s.WriteString("</caption>")
	}
	for _, r := range b.Rader {
		s.WriteString("<tr>")
		for _, c := range r {
			tag := "td"
			if c.Hovud {
				tag = "th"
			}
			s.WriteString("<" + tag + ` class="tekst"`)
			attributt(s, "data-b", b.Id)
			attributt(s, "colspan", taltekst(c.Spenn))
			attributt(s, "rowspan", taltekst(c.Ned))
			s.WriteString(">")
			teiknBitar(s, c.Bitar)
			s.WriteString("</" + tag + ">")
		}
		s.WriteString("</tr>")
	}
	s.WriteString("</table></div>\n")
}

// teiknNotemerke: talet er teikna av stilarket, som sidetali.
func teiknNotemerke(s *strings.Builder, n *bok.NoteRef) {
	if n.Block == "" {
		return
	}
	s.WriteString(`<a class="notemerke" role="doc-noteref"`)
	attributt(s, "href", strings.TrimPrefix(n.Part, "a")+"#"+n.Block)
	attributt(s, "data-note", n.Block)
	attributt(s, "data-n", n.Mark)
	attributt(s, "aria-label", "Note "+n.Mark)
	s.WriteString("></a>")
}

func teiknBitar(s *strings.Builder, bitar []bok.Bit) {
	for _, b := range bitar {
		if b.Picture != nil {
			teiknBilete(s, b.Picture, "i-lina")
			continue
		}
		if b.Note != nil {
			teiknNotemerke(s, b.Note)
			continue
		}
		if b.Side > 0 {
			// Talet ligg i ein attributt og vert teikna av
			// stilarket, so det korkje kjem med i uppslag, i kort
			// eller i det ein kopierar.
			nr := strconv.Itoa(b.Side)
			s.WriteString(`<span class="sidetal" id="side` + nr +
				`" data-side="` + nr + `"></span>`)
			continue
		}
		slutt := ""
		if b.Href != "" {
			s.WriteString(`<a class="i-tekst" href="` +
				template.HTMLEscapeString(b.Href) +
				`" target="_blank" rel="noreferrer">`)
			slutt = "</a>"
		}
		for _, m := range []struct {
			er        bool
			opn, latt string
		}{
			{b.Kursiv, "<em>", "</em>"},
			{b.Feit, "<strong>", "</strong>"},
			{b.Kapiteel, `<span class="kap">`, "</span>"},
			{b.Heva, "<sup>", "</sup>"},
			{b.Senka, "<sub>", "</sub>"},
			{b.Code, "<code>", "</code>"},
		} {
			if m.er {
				s.WriteString(m.opn)
				slutt = m.latt + slutt
			}
		}
		s.WriteString(strings.ReplaceAll(
			template.HTMLEscapeString(b.T), "\n", "<br>"))
		s.WriteString(slutt)
	}
}

// Runs is the HTML of the runs in one block.
func Runs(runs []bok.Bit) template.HTML {
	var s strings.Builder
	teiknBitar(&s, runs)
	return template.HTML(s.String())
}

// Sats er blokkene i kapitlet, ferdig sette.
func (k Kapittel) Sats() template.HTML { return teikn(k.Blokker) }

// Sats er den vanlege satsen i biten, naar han ikkje er eit par.
func (b Bit) Sats() template.HTML { return teikn(b.Blokker) }

// Liner er strofa, line for line.
func (s Strofe) Liner() template.HTML { return teikn(s.liner) }
