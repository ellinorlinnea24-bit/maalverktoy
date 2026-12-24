package epub

// Bøker som er gjorde av ein PDF, hev med seg det som stod paa papiret:
// tittelen og sidetalet nedst paa kvar sida, midt i setningane, og
// kapitli som vanlege avsnitt. Her vert dei til bøker att. Kvar regel
// krev at boki sjølv prov det; elles stend ho som ho er.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"aasen/internal/bok"
)

const (
	minFeet     = 8   // so mange sidetal paa rad lyt det vera
	minRepeats  = 8   // i so mange kapittel lyt lina standa
	minChapters = 3   // so mange kapittel lyt boki telja
	minChapter  = 500 // teikn i det stuttaste kapitlet
	minOpen     = 40  // stuttare liner vert ikkje skorne yver
	outline     = "Document Outline"
)

var (
	rePage = regexp.MustCompile(`^(?i:page|side|sida) (\d{1,4})$`)
	// reLabel er «Chapter Twelve», «Kapittel 3» eller «PART II».
	reLabel = regexp.MustCompile(`(?i)^(chapter|kapit+el|part|del) ` +
		`(\d{1,3}|[ivxlc]+|` + tens + `|` + units + `|` + tens +
		`-` + units + `)\.?$`)
)

const (
	units = `(?:one|two|three|four|five|six|seven|eight|nine|ten|` +
		`eleven|twelve|thirteen|fourteen|fifteen|sixteen|` +
		`seventeen|eighteen|nineteen)`
	tens = `(?:twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)`
)

// tidy ryddar i kapitli. named segjer kva for nokre innhaldslista hev
// eit namn paa.
func (b *Bok) tidy(ark *arkiv, named []bool) {
	b.dropOutline()
	b.dropCoverCopy(ark)
	b.dropFeet()
	b.dropRepeats()
	b.labels(named)
}

func text(bl *bok.Blokk) string { return rein(bl.Tekst()) }

func isPara(bl *bok.Blokk) bool { return bl.Slag == bok.Avsnitt }

// setBlocks gjev kapitlet nye blokker, og den reine teksten av deim.
func (k *Kapittel) setBlocks(bb []*bok.Blokk) {
	k.Blokker = bb
	var s strings.Builder
	for _, bl := range bb {
		if t := text(bl); t != "" {
			s.WriteString(t + "\n")
		}
	}
	k.Tekst = strings.TrimSpace(s.String())
}

// dropOutline tek burt innhaldslista calibre set sist i ei bok som var
// ein PDF.
func (b *Bok) dropOutline() {
	n := len(b.Kapittel) - 1
	if n < 1 {
		return
	}
	bb := b.Kapittel[n].Blokker
	if len(bb) > 0 && bb[0].Slag == bok.Yverskrift &&
		text(bb[0]) == outline {
		b.Kapittel = b.Kapittel[:n]
	}
}

// dropFeet tek burt botnen av sidone, og bøter setningane deim skar yver.
func (b *Bok) dropFeet() {
	var page []*bok.Blokk
	last, rising := 0, 0
	for i := range b.Kapittel {
		if b.Kapittel[i].Bitar != nil {
			return
		}
		for _, bl := range b.Kapittel[i].Blokker {
			m := rePage.FindStringSubmatch(text(bl))
			if m == nil || !isPara(bl) {
				continue
			}
			nr, _ := strconv.Atoi(m[1])
			if page = append(page, bl); nr == last+1 {
				rising++
			}
			last = nr
		}
	}
	if rising < minFeet || rising < len(page)-1 {
		return
	}
	running := []string{b.Tittel, b.Forfattar}
	isFoot := func(bl *bok.Blokk) bool {
		return isPara(bl) && (slices.Contains(page, bl) ||
			text(bl) != "" && slices.Contains(running, text(bl)))
	}
	for i := range b.Kapittel {
		k := &b.Kapittel[i]
		var out []*bok.Blokk
		join := false
		for bb := k.Blokker; len(bb) > 0; {
			n := 0
			for n < len(bb) && isFoot(bb[n]) {
				n++
			}
			// Tittelen aaleine er tittelen; berre attmed eit
			// sidetal er han botnen av sida.
			if n > 0 && slices.ContainsFunc(bb[:n], func(
				x *bok.Blokk) bool {
				return slices.Contains(page, x)
			}) {
				if len(out) > 0 {
					p := out[len(out)-1]
					cutTail(p, bb[:n], running)
					join = isOpen(p)
				}
				bb = bb[n:]
				continue
			}
			if join && isPara(bb[0]) &&
				!reLabel.MatchString(text(bb[0])) {
				p := out[len(out)-1]
				space := []bok.Bit{{T: " "}}
				if strings.HasSuffix(text(p), "-") &&
					!strings.HasSuffix(text(p), " -") {
					space = nil // «raud-» og «maala»
				}
				p.Bitar = bok.Reins(slices.Concat(p.Bitar,
					space, bb[0].Bitar))
			} else {
				out = append(out, bb[0])
			}
			join, bb = false, bb[1:]
		}
		k.setBlocks(out)
	}
}

// cutTail tek burt namnet som heng att sist i avsnittet p naar det vantar
// i botnen av sida.
func cutTail(p *bok.Blokk, foot []*bok.Blokk, running []string) {
	n := len(p.Bitar)
	if !isPara(p) || n == 0 {
		return
	}
	last := &p.Bitar[n-1]
	for _, name := range running {
		if name == "" || slices.ContainsFunc(foot,
			func(x *bok.Blokk) bool { return text(x) == name }) {
			continue
		}
		t, ok := strings.CutSuffix(strings.TrimSpace(last.T), name)
		// Er namnet heile avsnittet eller ein del av ordet, stend
		// det.
		if ok && t != strings.TrimRight(t, " -") {
			last.T = strings.TrimSpace(t)
			return
		}
	}
}

// isOpen segjer um avsnittet sluttar midt i ei setning. Ei stutt lina
// («Slutt», «Chapter One») hev ikkje punktum, men er heil.
func isOpen(p *bok.Blokk) bool {
	t := text(p)
	return isPara(p) && len(t) >= minOpen &&
		!strings.ContainsAny(t[len(t)-1:], `.!?:;"')*]`) &&
		!slices.ContainsFunc([]string{"”", "’", "»", "…", "“"},
			func(s string) bool { return strings.HasSuffix(t, s) })
}

// dropRepeats tek burt lina som stend sist eller fyrst i mest alle kapitli:
// «Denne boki høyrer til …». Den fyrste stend.
func (b *Bok) dropRepeats() {
	for _, last := range []bool{true, false} {
		at := map[string][]*bok.Blokk{}
		texts := 0
		for i := range b.Kapittel {
			bl := b.Kapittel[i].edge(last)
			if bl == nil {
				continue
			}
			texts++
			if isPara(bl) {
				at[text(bl)] = append(at[text(bl)], bl)
			}
		}
		for _, bb := range at {
			if len(bb) < minRepeats || 10*len(bb) < 9*texts {
				continue
			}
			for i := range b.Kapittel {
				k := &b.Kapittel[i]
				if k.Bitar != nil {
					continue
				}
				e := k.edge(last)
				if slices.Contains(bb[1:], e) {
					k.without(e)
				}
			}
		}
	}
}

// edge er den siste eller fyrste blokki med tekst, notone frarekna.
func (k *Kapittel) edge(last bool) *bok.Blokk {
	var out *bok.Blokk
	for _, bl := range k.Blokker {
		if bl.Slag == bok.Note || text(bl) == "" {
			continue
		}
		if out = bl; !last {
			break
		}
	}
	return out
}

func (k *Kapittel) without(bl *bok.Blokk) {
	k.setBlocks(slices.DeleteFunc(slices.Clone(k.Blokker),
		func(x *bok.Blokk) bool { return x == bl }))
}

// labels gjer «CHAPTER ONE» til yverskrift, og deler eit dokument med
// fleire kapittel i.
func (b *Bok) labels(named []bool) {
	isLabel := b.findLabels()
	if len(isLabel) == 0 {
		return
	}
	var out []Kapittel
	section, split := "", false
	for i, k := range b.Kapittel {
		cuts := k.cuts(isLabel)
		if len(cuts) < 2 && !(split && !named[i]) {
			out, split = append(out, k), false
			continue
		}
		start := 0
		for _, c := range append(cuts, len(k.Blokker)) {
			bb := k.Blokker[start:c]
			start = c
			if len(bb) == 0 {
				continue
			}
			label := slices.ContainsFunc(bb[:1], func(
				x *bok.Blokk) bool {
				return isLabel[x]
			})
			if !label && split && !named[i] {
				// Fili byrjar midt i eit kapittel.
				p := &out[len(out)-1]
				p.setBlocks(slices.Concat(p.Blokker, bb))
				continue
			}
			n := Kapittel{Side: k.Side, Maal: k.Maal}
			n.setBlocks(bb)
			n.Tittel, _, _ = strings.Cut(n.Tekst, "\n")
			n.Tittel = stutt(n.Tittel, 40)
			for _, bl := range bb {
				if !isLabel[bl] {
					break
				}
				n.Tittel = text(bl)
				if isPartLabel(bl) {
					section = n.Tittel
				}
			}
			n.Bolk = section
			out, split = append(out, n), true
		}
	}
	b.Kapittel = out
}

func isPartLabel(bl *bok.Blokk) bool {
	t := strings.ToLower(text(bl))
	return strings.HasPrefix(t, "part") || strings.HasPrefix(t, "del")
}

// cuts er plassane i kapitlet der eit nytt kapittel byrjar. «PART TWO»
// rett fyre «CHAPTER NINE» høyrer til det kapitlet.
func (k *Kapittel) cuts(isLabel map[*bok.Blokk]bool) (at []int) {
	if k.Bitar != nil {
		return nil
	}
	for i, bl := range k.Blokker {
		if isLabel[bl] && !(i > 0 && isLabel[k.Blokker[i-1]]) {
			at = append(at, i)
		}
	}
	return at
}

// headingNext segjer um det fyrste etter bileti er ei yverskrift.
func headingNext(bb []*bok.Blokk) bool {
	for _, bl := range bb {
		if bl.Slag != bok.Figure {
			return bl.Slag == bok.Yverskrift
		}
	}
	return false
}

// findLabels finn avsnitti som er namnet paa eit kapittel, og gjer deim
// til yverskrifter. I ei innhaldslista stend dei tett; her lyt det vera
// eit kapittel imillom, og kvart namn stend éin gong.
func (b *Bok) findLabels() map[*bok.Blokk]bool {
	var chapters, parts []*bok.Blokk
	size := map[*bok.Blokk]int{}
	seen := map[string]bool{}
	var now *bok.Blokk
	for i := range b.Kapittel {
		bb := b.Kapittel[i].Blokker
		for j, bl := range bb {
			t := text(bl)
			if !isPara(bl) || !reLabel.MatchString(t) {
				size[now] += len(t)
				continue
			}
			low := strings.ToLower(t)
			if seen[low] || headingNext(bb[j+1:]) {
				return nil
			}
			seen[low] = true
			if isPartLabel(bl) {
				parts = append(parts, bl)
				continue
			}
			chapters, now = append(chapters, bl), bl
		}
	}
	if len(chapters) < minChapters {
		return nil
	}
	out := map[*bok.Blokk]bool{}
	for _, bl := range chapters {
		if size[bl] < minChapter {
			return nil
		}
		out[bl] = true
	}
	for _, bl := range parts {
		out[bl] = true
	}
	for bl := range out {
		bl.Slag, bl.Nivaa = bok.Yverskrift, 2
	}
	return out
}
