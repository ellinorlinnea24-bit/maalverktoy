package main

// DraCor hev mist sume replikkar og anvisningar paa vegen fraa Henrik
// Ibsens skrifter: i Peer Gynt ein bit av den siste samtala med Aase.
// Dei stend i kjelda, og vert sette inn att i TEI-en der dei høyrer til.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"aasen/internal/tei"
)

// leaf er det minste som vert sett inn: ei yverskrift, eit namn, ei
// anvisning, ei verslina eller eit avsnitt.
type leaf struct {
	kind       string // «head», «speaker», «stage», «l» eller «p»
	speech     int    // kva for ein <sp>, eller -1
	groups     int    // so mange <lg> er opne
	letters    []rune
	inner      string // innhaldet som TEI
	start, end int    // plassen i fili
}

type speech struct {
	who        string
	start, end int
	leaves     []int
}

// play er eit stykke som ei rad med leaf, or anten kjelda eller DraCor.
type play struct {
	leaves   []leaf
	speeches []speech
}

// readPlay les teksti. Elementi i kjelda heiter hisSp, hisStage og hisLg.
func readPlay(r io.Reader, his bool) (*play, error) {
	d := xml.NewDecoder(r)
	p := &play{}
	var open []string // elementi me stend i
	var cur *leaf
	var inner strings.Builder
	speechNow, groups, leafDepth := -1, 0, 0
	// Prologen til Sancthansnatten stend i <front> hjaa DraCor.
	inText := func() bool {
		return slices.Contains(open, "body") || !his &&
			slices.Contains(open, "front") && slices.Contains(open, "div")
	}
	for {
		at := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			return p, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := teiName(t.Name.Local)
			if name == "note" || name == "figure" || name == "castList" {
				if err := d.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			open = append(open, name)
			if !inText() {
				continue
			}
			switch {
			case cur != nil:
				if name == "emph" || name == "stage" {
					inner.WriteString("<" + name + ">")
				}
			case name == "sp":
				speechNow = len(p.speeches)
				p.speeches = append(p.speeches,
					speech{who: attrOf(t, "who"), start: at})
			case name == "lg":
				groups++
			case isLeaf(name):
				cur = &leaf{kind: name, speech: speechNow,
					groups: groups, start: at}
				inner.Reset()
				leafDepth = len(open)
			}
		case xml.EndElement:
			name, end := open[len(open)-1], int(d.InputOffset())
			switch {
			case cur != nil && len(open) == leafDepth:
				cur.end = end
				cur.inner = strings.Join(strings.Fields(inner.String()), " ")
				if speechNow >= 0 {
					sp := &p.speeches[speechNow]
					sp.leaves = append(sp.leaves, len(p.leaves))
				}
				p.leaves = append(p.leaves, *cur)
				cur = nil
			case cur != nil:
				if name == "emph" || name == "stage" {
					inner.WriteString("</" + name + ">")
				}
			case name == "sp" && speechNow >= 0:
				p.speeches[speechNow].end = end
				speechNow = -1
			case name == "lg" && groups > 0:
				groups--
			}
			open = open[:len(open)-1]
		case xml.CharData:
			if cur != nil {
				// Eit lineskift i kjelda er berre eit mellomrom.
				xml.EscapeText(&inner, reSpace.ReplaceAll(t, []byte(" ")))
				cur.letters = append(cur.letters, tei.Letters(string(t))...)
			}
		}
	}
}

var reSpace = regexp.MustCompile(`\s+`)

func isLeaf(name string) bool {
	switch name {
	case "head", "speaker", "stage", "l", "p", "ab":
		return true
	}
	return false
}

func teiName(s string) string {
	if n, ok := strings.CutPrefix(s, "his"); ok {
		return strings.ToLower(n)
	}
	return s
}

func attrOf(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (p *play) letters() (out []rune) {
	for _, l := range p.leaves {
		out = append(out, l.letters...)
	}
	return out
}

// snap flyt holet so det byrjar og endar millom tvo leaf. «er» i «Han er
// her. Ho gaar. Hun er» kann høyra til anten den fyrste eller den siste
// setningi; berre den eine deilingi høver med linone. ok er false naar
// ingi gjer det, eller naar DraCor hev noko anna der.
func (g gap) snap(a []rune, border map[int]bool) (gap, bool) {
	if g.db > 0 {
		return g, false
	}
	k, ok := slide(a, g.a, g.a+g.da, border)
	g.a, g.b = g.a+k, g.b+k
	return g, ok
}

// slide er kor langt holet a[i:end] kann flytjast til baae endar stend
// millom tvo leaf.
func slide(a []rune, i, end int, border map[int]bool) (int, bool) {
	if border[i] && border[end] {
		return 0, true
	}
	for k := 1; i-k >= 0 && a[i-k] == a[end-k]; k++ {
		if border[i-k] && border[end-k] {
			return -k, true
		}
	}
	for k := 1; end+k <= len(a) && a[i+k-1] == a[end+k-1]; k++ {
		if border[i+k] && border[end+k] {
			return k, true
		}
	}
	return 0, false
}

// errManuscript: kjelda er eit handskrift med rettingar, og DraCor hev
// valt andre lesemaatar. Der kann ein ikkje sjaa kva som vantar.
var errManuscript = errors.New("handskrift; let teksti standa")

// filled er kor mykje som vart sett inn.
type filled struct{ speeches, lines, stages int }

// fill set inn i text, TEI-en fraa DraCor, det kjelda src hev attaat.
func fill(text, src []byte) ([]byte, filled, error) {
	var n filled
	his, err := readPlay(bytes.NewReader(src), true)
	if err != nil {
		return nil, n, err
	}
	ours, err := readPlay(bytes.NewReader(text), false)
	if err != nil {
		return nil, n, err
	}
	starts, border := map[int]int{}, map[int]bool{0: true}
	at := 0
	for i, l := range his.leaves {
		if len(l.letters) > 0 {
			starts[at] = i
		}
		at += len(l.letters)
		border[at] = true
	}
	a, b := his.letters(), ours.letters()
	f := filler{his: his, ours: ours, who: speakers(his, ours)}
	for _, g := range gaps(a, b) {
		if g.da == 0 {
			continue
		}
		g, ok := g.snap(a, border)
		if !ok {
			return nil, n, errManuscript
		}
		last, ok := starts[g.a+g.da]
		if !ok {
			last = len(his.leaves)
		}
		if err := f.gap(starts[g.a], last, g.b); err != nil {
			return nil, n, err
		}
	}
	slices.SortStableFunc(f.new, func(a, b insert) int {
		return a.at - b.at
	})
	var out bytes.Buffer
	from := 0
	for _, x := range f.new {
		out.Write(text[from:x.at])
		out.WriteString(x.tei)
		from = x.at
	}
	out.Write(text[from:])
	return out.Bytes(), f.n, nil
}

type insert struct {
	at  int
	tei string
}

type filler struct {
	his, ours *play
	who       map[string]string // id-en i kjelda -> hjaa DraCor
	new       []insert
	n         filled
}

// speakers finn kva DraCor kallar personane i kjelda. Dei hev oftast
// same namnet i replikkane sine.
func speakers(his, ours *play) map[string]string {
	name := func(p *play, s speech) string {
		for _, i := range s.leaves {
			if p.leaves[i].kind == "speaker" {
				return string(p.leaves[i].letters)
			}
		}
		return ""
	}
	ids := map[string]string{}
	for _, s := range ours.speeches {
		if n := name(ours, s); ids[n] == "" {
			ids[n] = s.who
		}
	}
	who := map[string]string{}
	for _, s := range his.speeches {
		if id := ids[name(his, s)]; id != "" && who[s.who] == "" {
			who[s.who] = id
		}
	}
	return who
}

// gap set inn leaf nummer from til to, etter dei fyrste at bokstavane.
func (f *filler) gap(from, to, at int) error {
	before, after, n := -1, -1, 0
	for i, l := range f.ours.leaves {
		if len(l.letters) == 0 {
			continue
		}
		if n < at {
			before = i
		} else if after < 0 {
			after = i
		}
		n += len(l.letters)
		if before == i && n > at {
			return fmt.Errorf("holet stend midt i «%s»", l.inner)
		}
	}
	// Replikkane paa kvar side kann vera byrja, eller halda fram.
	open, next := -1, -1
	if from > 0 {
		open = f.his.leaves[from-1].speech
	}
	if to < len(f.his.leaves) {
		next = f.his.leaves[to].speech
	}
	split := open >= 0 && next >= 0 && open != next && before >= 0 &&
		after >= 0 && f.ours.leaves[before].speech ==
		f.ours.leaves[after].speech
	if split {
		f.split(from, to, before, next)
		return nil
	}
	for i := from; i < to; {
		s := f.his.leaves[i].speech
		end := i + 1
		for end < to && f.his.leaves[end].speech == s {
			end++
		}
		tei := f.tei(i, end)
		switch {
		case s >= 0 && s == open && before >= 0:
			f.put(f.ours.leaves[before].end, tei)
		case s >= 0 && s == next && after >= 0:
			f.put(f.ours.leaves[after].start, tei)
		case s >= 0:
			f.put(f.between(before, after), f.open(s)+tei+"</sp>")
		default:
			f.put(f.between(before, after), tei)
		}
		i = end
	}
	return nil
}

// split er naar DraCor hev mist namnet paa den neste som talar òg, so
// tvo replikkar er vortne éin.
func (f *filler) split(from, to, before, next int) {
	last := f.ours.leaves[before]
	var s strings.Builder
	now := f.his.leaves[from-1].speech
	closing := strings.Repeat("</lg>", last.groups)
	for i := from; i <= to; i++ {
		sp := next
		if i < to {
			sp = f.his.leaves[i].speech
		}
		if sp != now {
			if now >= 0 {
				s.WriteString(closing + "</sp>")
				closing = ""
			}
			if sp >= 0 {
				s.WriteString(f.open(sp))
			}
			now = sp
		}
		if i < to {
			s.WriteString(f.tei(i, i+1))
		}
	}
	s.WriteString(strings.Repeat("<lg>", last.groups))
	f.put(last.end, s.String())
}

func (f *filler) open(speech int) string {
	who := f.his.speeches[speech].who
	if id := f.who[who]; id != "" {
		who = id
	} else {
		who = "#" + who
	}
	f.n.speeches++
	return `<sp who="` + who + `">`
}

func (f *filler) put(at int, tei string) {
	f.new = append(f.new, insert{at, tei})
}

// between er plassen millom replikkane. Stend baae sidone i same
// replikken, er det der.
func (f *filler) between(before, after int) int {
	if before < 0 {
		l := f.ours.leaves[after]
		if l.speech >= 0 {
			return f.ours.speeches[l.speech].start
		}
		return l.start
	}
	l := f.ours.leaves[before]
	if l.speech < 0 || after >= 0 &&
		f.ours.leaves[after].speech == l.speech {
		return l.end
	}
	return f.ours.speeches[l.speech].end
}

func (f *filler) tei(from, to int) string {
	var s strings.Builder
	for _, l := range f.his.leaves[from:to] {
		switch {
		case l.kind == "stage":
			f.n.stages++
		case l.speech < 0:
			continue // underskrifti til ei plansja
		case l.kind != "speaker":
			f.n.lines++
		}
		s.WriteString("<" + l.kind + ">" + l.inner + "</" + l.kind + ">")
	}
	return s.String()
}

// fillPlay skriv stykket paa nytt med det som vanta. Er alt der, vert
// fili ikkje rørd.
func fillPlay(dir, play, code string) (filled, error) {
	src, err := os.ReadFile(filepath.Join(dir, "his", code+".xml"))
	if err != nil {
		return filled{}, err
	}
	file := filepath.Join(dir, play+".xml")
	text, err := os.ReadFile(file)
	if err != nil {
		return filled{}, err
	}
	out, n, err := fill(text, src)
	if err != nil || n == (filled{}) {
		return n, err
	}
	if err := os.WriteFile(file+".new", out, 0o644); err != nil {
		return n, err
	}
	return n, os.Rename(file+".new", file)
}
