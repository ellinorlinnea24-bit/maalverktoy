package bok

// Yverskrifti slik ho skal lesast. I prenten stend «I» paa eit blad for
// seg og «1» øvst paa det neste; paa ein skjerm vert det «Del 1, kapittel
// 1». Teksten i blokkene er urørd, so merki held plassen sin.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// mostChapters: eit større tal er eit aarstal, og ikkje eit kapittel.
const mostChapters = 200

var (
	// Eit tal hev punktum eller lineskifte etter seg, eller stend aaleine.
	// «I» i «I skogen» er eit ord.
	reNumbered = regexp.MustCompile(
		`^([IVXLC]+|\d+)(?:\.?$|\.\s+|[^\S\n]*\n\s*)(.*)$`)
	reOrdinalPart = regexp.MustCompile(`(?i)^(\pL+) del\.?$`)
	rePartWord    = regexp.MustCompile(`(?i)^(?:del|part) \w+\.?$`)
	reChapterWord = regexp.MustCompile(`(?i)^(?:chapter|kapit\w+) \S+$`)
	ordinals      = map[string]int{"første": 1, "fyrste": 1, "andre": 2,
		"anden": 2, "annen": 2, "annan": 2, "tredje": 3, "fjerde": 4,
		"femte": 5, "sjette": 6, "sjuande": 7}
)

// numbered er talet fremst i s, og namnet etter det.
func numbered(s string) (n int, name string) {
	m := reNumbered.FindStringSubmatch(s)
	if m == nil {
		return 0, ""
	}
	if n, _ = strconv.Atoi(m[1]); n == 0 {
		n = romanNumber(m[1])
	}
	if n > mostChapters {
		return 0, ""
	}
	return n, m[2]
}

// romanNumber er 0 naar s ikkje er skrive som eit romartal skal.
func romanNumber(s string) (n int) {
	left := s
	for _, v := range []struct {
		s string
		n int
	}{{"C", 100}, {"XC", 90}, {"L", 50}, {"XL", 40}, {"X", 10},
		{"IX", 9}, {"V", 5}, {"IV", 4}, {"I", 1}} {
		for i := 0; i < 3 && strings.HasPrefix(left, v.s); i++ {
			n, left = n+v.n, left[len(v.s):]
			if len(v.s) == 2 {
				break
			}
		}
	}
	if left != "" {
		return 0
	}
	return n
}

// partLabel er bolken og namnet hans: «Del 1» og «Siss og Unn».
func partLabel(s string) (label, name string) {
	n, name := numbered(s)
	if m := reOrdinalPart.FindStringSubmatch(s); m != nil {
		n = ordinals[strings.ToLower(m[1])]
	}
	if n == 0 {
		return s, ""
	}
	return fmt.Sprintf("Del %d", n), name
}

// PartName er namnet paa ein bolk i innhaldslista.
func PartName(s string) string { return withName(partLabel(s)) }

func withName(label, name string) string {
	if name == "" {
		return label
	}
	return label + ": " + name
}

// headingLabel er heile yverskrifti til eit kapittel, eller "" naar ho
// skal standa som i boki, og linone i henne. first: bolken byrjar her.
func headingLabel(part, chapter string, first bool) (string, *Opening) {
	n, name := numbered(chapter)
	onlyNumber := n > 0 && name == ""
	if chapter == "" || chapter[0] > '9' {
		n = 0 // romartal paa kapittel stend som i boki
	}
	if part == "" {
		if n > 0 && onlyNumber {
			label := fmt.Sprintf("Kapittel %d", n)
			return label, &Opening{Title: label}
		}
		return "", nil
	}
	number := fmt.Sprintf("apittel %d", n)
	if n > 0 {
		chapter = withName("K"+number, name)
	} else if !first && !reChapterWord.MatchString(chapter) {
		return "", nil
	}
	label, title := partLabel(part)
	if first && title != "" {
		return label + ": " + title + "\n" + chapter,
			&Opening{Over: label, Title: title, Section: chapter}
	}
	// Bolken stend berre der han byrjar. Hev han ikkje namn, er
	// nummeret tittelen hans.
	o := &Opening{Title: chapter}
	if first {
		o = &Opening{Title: label, Section: chapter}
	} else if name != "" {
		o = &Opening{Over: "K" + number, Title: name}
	}
	if n > 0 {
		chapter = withName("k"+number, name)
	}
	return label + ", " + chapter, o
}

// isPartHeading segjer um s er namnet paa ein bolk og next eit kapittel.
func isPartHeading(s, next string) bool {
	m := reOrdinalPart.FindStringSubmatch(s)
	if !rePartWord.MatchString(s) &&
		(m == nil || ordinals[strings.ToLower(m[1])] == 0) {
		return false
	}
	n, name := numbered(next)
	return n > 0 && name == "" || reChapterWord.MatchString(next)
}

// LabelHeadings set Label paa yverskriftene til kapitli. sections er
// bolken kvar del av boki høyrer til, eller "".
func (b *Bok) LabelHeadings(sections []string) {
	for i := range b.Delar {
		if d := &b.Delar[i]; d.Slag == "" {
			d.labelHeadings(sections[i])
			d.setOpenings()
		}
	}
}

func (d *Del) labelHeadings(section string) {
	bb := d.Blokker
	for len(bb) > 0 && bb[0].Slag == Figure {
		bb = bb[1:]
	}
	if len(bb) == 0 || !bb[0].heading() {
		return
	}
	h, first := bb[0], false
	text := strings.TrimSpace(h.Tekst())
	if len(bb) > 1 && bb[1].heading() {
		next := strings.TrimSpace(bb[1].Tekst())
		if h.Nivaa == 1 || isPartHeading(text, next) {
			h.Nivaa, first, section = 1, true, text
			h, text, bb = bb[1], next, bb[1:]
		}
	} else if h.Nivaa == 1 {
		label, name := partLabel(text)
		h.Label, h.Opening = withName(label, name), &Opening{Title: label}
		if name != "" {
			h.Opening = &Opening{Over: label, Title: name}
		}
		return
	}
	h.Label, h.Opening = headingLabel(section, text, first)
	if !first || h.Label == "" {
		return
	}
	// Sume filer hev alle kapitli i bolken.
	for _, x := range bb[1:] {
		t := strings.TrimSpace(x.Tekst())
		if n, name := numbered(t); x.heading() &&
			x.Nivaa == h.Nivaa && n > 0 && name == "" {
			x.Label, x.Opening = headingLabel(section, t, false)
		}
	}
}

func (b *Blokk) heading() bool {
	return b.Slag == Yverskrift && b.Role == ""
}
