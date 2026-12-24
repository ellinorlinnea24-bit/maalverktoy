package epub

// HTML-en vert teikna av blokkene i den sams modellen (internal/bok),
// so sida og ein lesar som hentar boki som data, hev same teksten og
// same id-ane.

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"

	"aasen/internal/bok"
	"aasen/internal/hyphen"
)

// Adressone er sette etter sida kapitlet stend paa, /bok/<id>/<nr>: eit
// bilete er «img/<namn>», og ei note i eit anna kapittel er
// «<nr>#<blokk>». So treng satsen ikkje vita kvar tenaren ligg.

// Sats er blokkene, ferdig sette, paa ei sida paa maalet lang. Ordi i
// avsnitti er merkte der dei kan delast, naar me hev reglar for maalet.
func Sats(bb []*bok.Blokk, lang string) template.HTML {
	return teikn(bb, lang)
}

func teikn(bb []*bok.Blokk, lang string) template.HTML {
	var s strings.Builder
	for i, b := range bb {
		if b.Slag == bok.Yverskrift && b.Nivaa == 1 && i+1 < len(bb) &&
			bb[i+1].Label != "" {
			// Bolken stend i yverskrifti under; her er berre staden.
			s.WriteString("<span")
			attributt(&s, "id", b.Id)
			s.WriteString("></span>\n")
			continue
		}
		teiknBlokk(&s, b, rulesFor(b, lang))
	}
	return template.HTML(s.String())
}

// rulesFor is how to split the words of a block, or nil: only prose is
// split, and only when the block and the page are in the same language.
// The stylesheet turns the browser's own rules off by the page's.
func rulesFor(b *bok.Blokk, lang string) *hyphen.Rules {
	prose := b.Slag == bok.Avsnitt || b.Slag == bok.Note
	if !prose || b.Role != "" || b.Label != "" ||
		b.Maal != "" && b.Maal != lang {
		return nil
	}
	return hyphen.For(lang)
}

func teiknBlokk(s *strings.Builder, b *bok.Blokk, r *hyphen.Rules) {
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
			tag = "h2"
		case 2, 3:
			tag = "h" + strconv.Itoa(b.Nivaa)
			if reBerreTal.MatchString(b.Tekst()) && b.Label == "" {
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
	if b.Opening != nil {
		klasse += " opening"
	}
	s.WriteString("<" + tag)
	attributt(s, "class", klasse+ramma(b))
	attributt(s, "id", b.Id)
	if b.Slag == bok.Note {
		attributt(s, "data-n", b.Nr)
	}
	s.WriteString(">")
	switch o := b.Opening; {
	case o == nil:
		setRuns(s, b.Bitar, r)
	case b.Label != "":
		// Teksten i boki er med, so plassane til merki er dei same.
		s.WriteString(`<span class="heading-label">`)
		openingLine(s, "over", bok.Bit{T: o.Over})
		openingLine(s, "title", bok.Bit{T: o.Title})
		openingLine(s, "section", bok.Bit{T: o.Section})
		s.WriteString(`</span><span class="visuelt-skjult" ` +
			`aria-hidden="true">`)
		teiknBitar(s, b.Bitar)
		s.WriteString("</span>")
	case o.Title == "":
		openingLine(s, "over", b.Bitar...)
	case o.Over == "":
		openingLine(s, "title", b.Bitar...)
	default:
		over, title := cutLine(b.Bitar)
		openingLine(s, "over", over...)
		openingLine(s, "title", title...)
	}
	s.WriteString("</" + tag + ">\n")
}

// openingLine er éi line i ei yverskrift (bok.Opening). Den indre
// spanen held teksten i hop millom dei tvo linone i satsen.
func openingLine(s *strings.Builder, line string, runs ...bok.Bit) {
	if len(runs) == 1 && runs[0] == (bok.Bit{}) {
		return
	}
	s.WriteString(`<span class="opening-` + line + `"><span>`)
	teiknBitar(s, runs)
	s.WriteString("</span></span>")
}

// cutLine deler bitane etter det fyrste lineskiftet, som stend att i den
// fyrste luten, so plassane i teksten er dei same.
func cutLine(runs []bok.Bit) (over, rest []bok.Bit) {
	for i, b := range runs {
		k := strings.Index(b.T, "\n") + 1
		if k == 0 {
			continue
		}
		head, tail := b, b
		head.T, tail.T = b.T[:k], b.T[k:]
		over = append(append(over, runs[:i]...), head)
		if tail.T != "" {
			rest = append(rest, tail)
		}
		return over, append(rest, runs[i+1:]...)
	}
	return runs, nil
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
	setRuns(s, bitar, nil)
}

// aHyphen is a place to split a word. It is empty, and the stylesheet
// draws the hyphen, so the text, what is copied, and the places of marks
// and cards are the same with it and without.
const aHyphen = `<i class="hyphen"></i>`

// breaksIn is where to split the words in each run, as offsets in its
// text. A word can go on from one run to the next.
func breaksIn(runs []bok.Bit, r *hyphen.Rules) [][]int {
	at := make([][]int, len(runs))
	if r == nil {
		return at
	}
	var text strings.Builder
	start := make([]int, len(runs)+1)
	for i, b := range runs {
		start[i] = text.Len()
		if b.Picture != nil || b.Code || b.Heva || b.Senka {
			text.WriteString("\ufffc") // no letters to split
		} else {
			text.WriteString(b.T)
		}
	}
	start[len(runs)] = text.Len()
	i := 0
	for _, q := range r.Breaks(text.String()) {
		for q >= start[i+1] {
			i++
		}
		at[i] = append(at[i], q-start[i])
	}
	return at
}

func setRuns(s *strings.Builder, runs []bok.Bit, r *hyphen.Rules) {
	breaks := breaksIn(runs, r)
	for i, b := range runs {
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
		from := 0
		for _, q := range breaks[i] {
			setText(s, b.T[from:q])
			s.WriteString(aHyphen)
			from = q
		}
		setText(s, b.T[from:])
		s.WriteString(slutt)
	}
}

func setText(s *strings.Builder, t string) {
	s.WriteString(strings.ReplaceAll(
		template.HTMLEscapeString(t), "\n", "<br>"))
}

// Runs is the HTML of the runs in one block.
func Runs(runs []bok.Bit) template.HTML {
	var s strings.Builder
	teiknBitar(&s, runs)
	return template.HTML(s.String())
}

// Prose is the runs of b, on a page in lang, with the places to split the
// words.
func Prose(b *bok.Blokk, lang string) template.HTML {
	var s strings.Builder
	setRuns(&s, b.Bitar, rulesFor(b, lang))
	return template.HTML(s.String())
}

// Sats er blokkene i kapitlet, ferdig sette paa ei sida paa maalet lang.
func (k Kapittel) Sats(lang string) template.HTML {
	return teikn(k.Blokker, lang)
}

// Sats er den vanlege satsen i biten, naar han ikkje er eit par.
func (b Bit) Sats(lang string) template.HTML {
	return teikn(b.Blokker, lang)
}

// Liner er strofa, line for line. Vers vert aldri delt.
func (s Strofe) Liner() template.HTML { return teikn(s.liner, "") }
