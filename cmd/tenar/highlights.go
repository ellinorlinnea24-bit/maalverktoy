package main

// Merki: orda ein lesar hev streka under, med eller utan note. Dei er
// hendingar i loggen (SPEC.md); her vert dei leita upp i boki slik ho er
// no, og eit merkt stykke vert eit kort. Resten gjer highlights.js.

import (
	"net/http"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"aasen/internal/bok"
	"aasen/internal/drill"
)

// mark er eit merke slik sida fær det. Loose: orda finst ikkje lenger i
// boki; daa er staden den dei stod paa.
type mark struct {
	Id    string `json:"id"`
	N     int    `json:"n"`
	Part  int    `json:"part"` // fraa 0
	Block string `json:"block"`
	From  int    `json:"from"`
	Last  string `json:"last"`
	To    int    `json:"to"`
	Text  string `json:"text"`
	Note  string `json:"note"`
	Card  bool   `json:"card"`
	Loose bool   `json:"loose,omitempty"`
}

type marklist struct {
	Parts []string `json:"parts"` // adressone til delane
	Marks []mark   `json:"marks"`
	// Ordkorti i boki, og merket kvart av deim kom av (marks.js).
	Cards map[string]string `json:"cards"`
}

func (b *Bibliotek) markRoutes(mux *http.ServeMux, g base) {
	mux.HandleFunc("GET /marks/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		l := b.marks(r.PathValue("id"))
		if l == nil {
			http.NotFound(w, r)
			return
		}
		l.Parts = g.vegAll(l.Parts)
		svarJSON(w, l)
	})
}

// markOf er merket slik loggen fortel um det.
func markOf(m drill.Mark, card bool) mark {
	last := m.Last
	if last == "" {
		last = m.Block
	}
	return mark{Id: m.Mark, N: min(max(m.N, 1), 4),
		Part: max(0, delNr(m.Part)), Block: m.Block, From: m.From,
		Last: last, To: m.To, Text: m.Text, Note: m.Note, Card: card}
}

// marks er merki i ei bok, i den rekkja dei stend; nil utan bok.
func (b *Bibliotek) marks(id string) *marklist {
	boki, bk := b.model(id), b.anyBook(id)
	if boki == nil || bk == nil {
		return nil
	}
	l := &marklist{[]string{}, []mark{}, map[string]string{}}
	for _, d := range bk.Delar {
		l.Parts = append(l.Parts, d.Lenkja)
	}
	b.kort.Look(func(s *drill.State) {
		for card, e := range s.Info {
			if e.Book == id && e.Kind == drill.Word {
				l.Cards[card] = e.Mark
			}
		}
		for _, m := range s.Marks {
			if m.Book == id {
				_, card := s.Info[markCardId(m)]
				l.Marks = append(l.Marks, markOf(m, card))
			}
		}
	})
	f := finder{boki, map[int][]column{}}
	order := map[string]int{}
	for i := range l.Marks {
		order[l.Marks[i].Id] = f.place(&l.Marks[i])
	}
	slices.SortFunc(l.Marks, func(x, y mark) int {
		for _, d := range []int{x.Part - y.Part,
			order[x.Id] - order[y.Id], x.From - y.From} {
			if d != 0 {
				return d
			}
		}
		return strings.Compare(x.Id, y.Id)
	})
	return l
}

// ---- Leita upp ------------------------------------------------------

// column er teksten i ein del, berre bokstavar og tal, so korkje
// teiknsetjing, mellomrom eller blokkskil stend i vegen naar me leitar.
// Bokstavane er smaa: ei yverskrift kann ha vore i versalar.
// Er delen tvimaalt, er det éi kolonne for kvart maal.
type column struct {
	lang string
	text string
	at   []spot // éin for kvar byte i text
}

// spot er kvar ein bokstav stend: blokki i delen, og plassen i henne i
// UTF-16-einingar.
type spot struct{ block, from, to int }

type finder struct {
	boki    *bok.Bok
	columns map[int][]column
}

// add legg bokstavane i blokk nr i attaat kolonna.
func (c *column) add(s string, i int) {
	var t strings.Builder
	at := 0
	for _, r := range s {
		n := max(1, utf16.RuneLen(r))
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			if r = unicode.ToLower(r); r == 'ſ' {
				r = 's'
			}
			size, _ := t.WriteRune(r)
			for range size {
				c.at = append(c.at, spot{i, at, at + n})
			}
		}
		at += n
	}
	c.text += t.String()
}

func (f finder) in(part int) []column {
	if cc, ok := f.columns[part]; ok {
		return cc
	}
	blocks := f.boki.Delar[part].Blokker
	var langs []string
	for _, bl := range blocks {
		if bl.Par != "" && !slices.Contains(langs, bl.Maal) {
			langs = append(langs, bl.Maal)
		}
	}
	if langs == nil {
		langs = []string{""}
	}
	var cc []column
	for _, lang := range langs {
		c := column{lang: lang}
		for i, bl := range blocks {
			if bl.Id != "" && (bl.Par == "" || bl.Maal == lang) {
				c.add(bl.Tekst(), i)
			}
		}
		cc = append(cc, c)
	}
	f.columns[part] = cc
	return cc
}

// index er den fyrste bokstaven som ikkje stend fyre staden.
func (c *column) index(block, from int) int {
	return sort.Search(len(c.at), func(i int) bool {
		s := c.at[i]
		return s.block > block || s.block == block && s.from >= from
	})
}

// nearest er den staden q stend som er næmast want, eller -1.
func (c *column) nearest(q string, want int) int {
	best := -1
	for i := 0; i <= len(c.text)-len(q); i++ {
		j := strings.Index(c.text[i:], q)
		if j < 0 {
			break
		}
		i += j
		if best >= 0 && i-want >= want-best {
			break // herifraa vert det berre lenger undan
		}
		best = i
	}
	return best
}

func (f finder) blockAt(id string) (part, block int) {
	for i, d := range f.boki.Delar {
		for j, bl := range d.Blokker {
			if bl.Id == id && id != "" {
				return i, j
			}
		}
	}
	return -1, -1
}

// place set merket der orda stend no, og gjev nummeret paa blokki, til
// aa sortera etter. Blokki gjeld fyrst; er ho burte, leitar me i heile
// boki.
func (f finder) place(m *mark) int {
	var q column
	q.add(m.Text, 0)
	part, block := f.blockAt(m.Block)
	parts := []int{part}
	if part < 0 {
		parts = parts[:0]
		for i := range f.boki.Delar {
			parts = append(parts, i)
		}
	}
	for _, i := range parts {
		for _, c := range f.in(i) {
			if q.text != "" && f.placeIn(m, &c, q.text, i, block) {
				_, block = f.blockAt(m.Block)
				return block
			}
		}
	}
	m.Loose = true
	if part >= 0 {
		m.Part = part
	}
	return block
}

func (f finder) placeIn(m *mark, c *column, q string,
	part, block int) bool {
	blocks := f.boki.Delar[part].Blokker
	if block >= 0 && blocks[block].Par != "" &&
		blocks[block].Maal != c.lang {
		return false // same ordet kann finnast i det andre maalet
	}
	want := c.index(block, m.From)
	i := c.nearest(q, want)
	if i < 0 {
		return false
	}
	m.Part = part
	// Stend alt som det stod, gjeld plassane i loggen: dei hev med
	// teiknsetjingi i endane.
	if _, last := f.blockAt(m.Last); i == want && block >= 0 &&
		c.index(last, m.To) == i+len(q) {
		return true
	}
	a, z := c.at[i], c.at[i+len(q)-1]
	m.Block, m.From = blocks[a.block].Id, a.from
	m.Last, m.To = blocks[z.block].Id, z.to
	return true
}

// ---- Korti ----------------------------------------------------------

func passageCardId(book, mark string) string {
	return drill.Passage + ":" + book + ":" + mark
}

// markCardId er kortet eit merke gjev: eit ord vert eit vanleg ordkort,
// eit lenger stykke vert gøymt for seg.
func markCardId(m drill.Mark) string {
	if m.Text != "" && reOrd.FindString(m.Text) == m.Text {
		return ordkortId(m.Book, m.Text)
	}
	return passageCardId(m.Book, m.Mark)
}

// cardIn er kortet id, med noti slik ho er no.
func (b *Bibliotek) cardIn(s *drill.State, id string) Kort {
	e := s.Info[id]
	c := b.kortAv(e)
	c.Note = s.Marks[e.Mark].Note
	return c
}

func (b *Bibliotek) passageQuestion(c Kort, sp Spursmaal) Spursmaal {
	sp.Spurnad = "Kva ord manglar?"
	sp.Passage = true
	if m := b.model(c.Bok); m != nil {
		sp.Maal = m.Maal
	}
	sp.Fyre, sp.Etter = cutOut(c.Tekst, c.Ord, c.Nr)
	return sp
}

// cutOut gjev det som stend fyre og etter form i teksten. from er i
// UTF-16-einingar.
func cutOut(text, form string, from int) (string, string) {
	t, w := utf16.Encode([]rune(text)), utf16.Encode([]rune(form))
	if from >= 0 && from+len(w) <= len(t) &&
		slices.Equal(t[from:from+len(w)], w) {
		return string(utf16.Decode(t[:from])),
			string(utf16.Decode(t[from+len(w):]))
	}
	before, after, ok := strings.Cut(text, form)
	if !ok {
		return "", ""
	}
	return before, after
}
