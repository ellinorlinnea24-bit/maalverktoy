package epub

// Programkode i ei EPUB. Ho stend i <pre> og <code>, men sume forlag
// hev berre vanlege avsnitt og ein klasse som stilarket set i
// skrivemaskinskrift.

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// codeLine er den lengste lina i eit vanleg avsnitt som kann vera kode.
// Er ho lengre, er det helst prosa i skrivemaskinskrift, og ho lyt faa
// bryta seg.
const codeLine = 100

var (
	monoFont = regexp.MustCompile(`(?i)font(-family)?\s*:[^;]*` +
		`(monospace|courier|consolas|menlo|monaco|typewriter|` +
		`\bmono\b|[a-z]Mono\b)`)
	// Berre reine veljarar: «.p3», «p.programs», «span.mono».
	oneClass = regexp.MustCompile(`^[a-zA-Z]*\.([\w-]+)$`)
)

// monoClasses er klassone stilarki i boki set i skrivemaskinskrift.
func (a *arkiv) monoClasses() map[string]bool {
	if a.monospaced != nil {
		return a.monospaced
	}
	a.monospaced = map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(a.filer)) {
		if !strings.EqualFold(path.Ext(name), ".css") {
			continue
		}
		raw, _ := a.les(name)
		css := utanMedia(stilmerknad.ReplaceAllString(string(raw), ""))
		for _, r := range stilregel.FindAllStringSubmatch(css, -1) {
			if !monoFont.MatchString(r[2]) {
				continue
			}
			for _, sel := range strings.Split(r[1], ",") {
				sel = strings.TrimSpace(sel)
				m := oneClass.FindStringSubmatch(sel)
				if m != nil {
					a.monospaced[m[1]] = true
				}
			}
		}
	}
	return a.monospaced
}

// mono segjer um elementet er i skrivemaskinskrift.
func (a *arkiv) mono(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Pre, atom.Code, atom.Tt, atom.Kbd, atom.Samp:
		return true
	case atom.Body, atom.Html:
		return false
	}
	if a == nil {
		return false
	}
	for _, k := range strings.Fields(attr(n, "class")) {
		if a.monoClasses()[k] {
			return true
		}
	}
	return false
}

// isCode segjer um blokki er kode og ikkje prosa med kode i.
func (b *blokk) isCode() bool {
	if b.slag != "p" {
		return false
	}
	if b.pre || b.item {
		return b.pre
	}
	some := false
	for _, x := range b.bitar {
		if strings.TrimSpace(x.T) == "" {
			continue
		}
		if !x.Code {
			return false
		}
		some = true
	}
	if !some {
		return false
	}
	code := bok.Blokk{Bitar: codeRuns(b.bitar, false)}
	for l := range strings.SplitSeq(code.Tekst(), "\n") {
		if bok.Lengd(l) > codeLine {
			return false
		}
	}
	return true
}

// codeRuns er bitane i ei kodeblokk. I <pre> stend alt som i fili; elles
// er innrykket hardt mellomrom, og det skal vera vanleg, so det ein
// kopierar, let seg køyra.
func codeRuns(runs []bok.Bit, pre bool) []bok.Bit {
	if !pre {
		runs = bok.Reins(runs)
	}
	var ut []bok.Bit
	for _, b := range runs {
		b.T = strings.NewReplacer("\u00a0", " ", "\t", "    ").
			Replace(b.T)
		if b.T != "" || b.Picture != nil || b.Note != nil ||
			b.Side > 0 {
			b.Code = false // heile blokki er det
			ut = append(ut, b)
		}
	}
	return trimLines(bok.Merge(ut))
}

// trimLines tek burt dei tome linone fyrst og sist, og held innrykket.
func trimLines(runs []bok.Bit) []bok.Bit {
	for len(runs) > 0 && runs[0].T != "" {
		line, rest, more := strings.Cut(runs[0].T, "\n")
		if !more || strings.TrimSpace(line) != "" {
			break
		}
		if runs[0].T = rest; rest == "" {
			runs = runs[1:]
		}
	}
	for n := len(runs); n > 0 && runs[n-1].T != ""; n = len(runs) {
		runs[n-1].T = strings.TrimRight(runs[n-1].T, " \n")
		if runs[n-1].T != "" {
			break
		}
		runs = runs[:n-1]
	}
	return runs
}
