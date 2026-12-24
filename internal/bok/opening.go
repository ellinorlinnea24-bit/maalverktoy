package bok

// Korleis eit kapittel opnar seg paa sida. Grammatikken set bolken i
// smaatt («Første Afdeling») yver namnet, og namnet millom tvo linor;
// alle bøker fær det same. Nettlesaren og telefonen teiknar etter dette.

import "strings"

// Opening er linone ei yverskrift vert vist som. Tome linor er burte.
type Opening struct {
	Over    string `json:"over,omitempty"`    // «Del 1: Siss og Unn»
	Title   string `json:"title,omitempty"`   // «Kapittel 1»
	Section string `json:"section,omitempty"` // «Kapittel 1: Siss»
}

// setOpenings set Opening paa yverskriftene som opnar eit kapittel: dei
// som hev ein Label, den fyrste i delen, og «Chapter 3» midt i ein del.
func (d *Del) setOpenings() {
	bb, start := d.Blokker, true
	for i, x := range bb {
		if !x.heading() || x.Boks {
			start = start && x.Slag == Figure
			continue
		}
		text := strings.TrimSpace(x.Tekst())
		opens := start || x.Nivaa < 3 && isChapterLine(firstLine(text))
		start = false
		var next *Blokk
		if i+1 < len(bb) && bb[i+1].heading() && !bb[i+1].Boks {
			next = bb[i+1]
		}
		if x.Nivaa == 1 && next != nil && next.Label != "" {
			continue // han stend i yverskrifti under
		}
		if x.Opening == nil {
			if !opens {
				continue
			}
			x.Opening = openingOf(text)
		}
		if next == nil || next.Label != "" || !x.isOver(next) {
			continue
		}
		// Namnet stend i ei yverskrift for seg.
		if x.Label != "" {
			text = x.Label
		}
		x.Opening = &Opening{Over: text}
		next.Opening = &Opening{Title: strings.TrimSpace(next.Tekst())}
	}
}

// isOver segjer um x er lina yver namnet, og next er namnet.
func (x *Blokk) isOver(next *Blokk) bool {
	t := x.Opening.Title
	if x.Opening.Section != "" || next.Nivaa > max(x.Nivaa, 2) ||
		isLineOver(strings.TrimSpace(next.Tekst())) {
		return false
	}
	return next.Nivaa == 2 && x.Nivaa == 3 || isLineOver(t)
}

// openingOf er linone i ei yverskrift som stend som i boki. Ei line som
// «Chapter 1» fremst høyrer yver namnet.
func openingOf(text string) *Opening {
	over, title, cut := strings.Cut(text, "\n")
	over, title = strings.TrimSpace(over), strings.TrimSpace(title)
	if cut && title != "" && isLineOver(over) {
		return &Opening{Over: over, Title: title}
	}
	return &Opening{Title: text}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

// isLineOver: «3», «Chapter 3», «Part II», «Spotlight on:».
func isLineOver(s string) bool {
	n, name := numbered(s)
	return n > 0 && name == "" || isChapterLine(s) ||
		strings.HasSuffix(s, ":")
}

func isChapterLine(s string) bool {
	return reChapterWord.MatchString(s) || rePartWord.MatchString(s)
}
