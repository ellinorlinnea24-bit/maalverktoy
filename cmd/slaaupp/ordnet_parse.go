package main

// Tydingane i artiklane fraa ws.dsl.dk (ordnet.go).

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// sense er ei heil tyding, slik ordboki skriv henne.
type sense struct {
	nr       string
	text     string
	examples []string
}

func hasClass(n *html.Node, class string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, a := range n.Attr {
		if a.Key == "class" {
			return slices.Contains(strings.Fields(a.Val), class)
		}
	}
	return false
}

// findAll gjev dei øvste nodane under n med ei av klassone.
func findAll(n *html.Node, classes ...string) (ut []*html.Node) {
	for c := range n.ChildNodes() {
		if slices.ContainsFunc(classes, func(k string) bool {
			return hasClass(c, k)
		}) {
			ut = append(ut, c)
		} else {
			ut = append(ut, findAll(c, classes...)...)
		}
	}
	return ut
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return oneLine(b.String())
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// ---- Den Danske Ordbog ----

// parseDDO les tydingane i den rekkja dei stend: 1, 1.a, 1.b, 2. Faste
// uttrykk er andre ord, og er berre med naar artikkelen ikkje hev anna.
func parseDDO(raw []byte) []sense {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var ut, idioms []sense
	for _, ar := range findAll(doc, "ar") {
		for _, d := range findAll(ar, "def", "idiom") {
			if hasClass(d, "def") {
				ut = append(ut, ddoSenses(d)...)
			}
		}
		for _, d := range findIdioms(ar) {
			for _, k := range findAll(d, "k")[:1] {
				for _, s := range ddoSenses(d) {
					s.text = nodeText(k) + ": " + s.text
					idioms = append(idioms, s)
				}
			}
		}
	}
	if len(ut) == 0 {
		return idioms
	}
	return ut
}

// findIdioms gjev kvart faste uttrykk. Dei ligg i ein «idiom» i hop.
func findIdioms(n *html.Node) (ut []*html.Node) {
	for c := range n.Descendants() {
		if hasClass(c, "idiom") && slices.ContainsFunc(
			slices.Collect(c.ChildNodes()), func(k *html.Node) bool {
				return hasClass(k, "k")
			}) {
			ut = append(ut, c)
		}
	}
	return ut
}

func ddoSenses(d *html.Node) (ut []sense) {
	var s sense
	var under []sense
	var synonyms []string
	for c := range d.ChildNodes() {
		switch {
		case hasClass(c, "l"):
			s.nr = nodeText(c)
		case hasClass(c, "dtrn"):
			s.text = nodeText(c)
		case hasClass(c, "synonyms"):
			for _, k := range findAll(c, "k") {
				synonyms = append(synonyms, nodeText(k))
			}
		case hasClass(c, "ex"):
			s.examples = append(s.examples, nodeText(c))
		case hasClass(c, "def"):
			under = append(under, ddoSenses(c)...)
		}
	}
	if s.text == "" { // sume tydingar er berre eit anna ord
		s.text = strings.Join(synonyms, ", ")
	}
	if s.text != "" {
		ut = append(ut, s)
	}
	return append(ut, under...)
}

// ---- Ordbog over det danske Sprog ----

// Artiklane i ODS er sette som paa prent: tydingi i kursiv, so sitati i
// vanleg skrift, og kjeldone deira i kursiv att. Ei tyding er difor
// kursiven fraa nummeret eller skiljet og fram til det fyrste sitatet.

// run er eit stykke tekst med éi skrift.
type run struct {
	text   string
	italic bool
	start  bool // ei ny tyding byrjar her
	nr     string
}

// mostODS er so mange tydingar me tek av éin artikkel. «gaa» hev yver fire
// hundrad, naar kvart skilje er ei; daa er berre dei nummererte med.
const mostODS = 30

func parseODS(raw []byte) (ut []sense) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	for _, m := range findAll(doc, "semem", "plusdel") {
		if hasClass(m, "plusdel") {
			continue // tillegget
		}
		var runs []run
		odsRuns(m, false, &runs)
		for len(runs) > 0 {
			n := 1
			for n < len(runs) && !runs[n].start {
				n++
			}
			s := sense{nr: runs[0].nr, text: odsMeaning(runs[:n])}
			if s.text != "" {
				ut = append(ut, s)
			}
			runs = runs[n:]
		}
	}
	if len(ut) > mostODS {
		ut = slices.DeleteFunc(ut, func(s sense) bool {
			return s.nr == ""
		})
	}
	return ut[:min(len(ut), mostODS)]
}

// odsSkip er tillegg, merke og lenkjor som ikkje er teksti sjølv.
var odsSkip = []string{"plusdel", "dotplusgruppe", "dotplus", "popup",
	"piktogram", "lydskrift"}

func odsRuns(n *html.Node, italic bool, ut *[]run) {
	for c := range n.ChildNodes() {
		switch {
		case c.Type == html.TextNode:
			*ut = append(*ut, run{text: c.Data, italic: italic})
		case slices.ContainsFunc(odsSkip, func(k string) bool {
			return hasClass(c, k)
		}):
		case hasClass(c, "dividerDouble"), hasClass(c, "divider"),
			hasClass(c, "hovedbetydning"),
			hasClass(c, "underbetydning"):
			nr, _, _ := strings.Cut(nodeText(c), ")")
			*ut = append(*ut, run{start: true, nr: nr})
		default:
			odsRuns(c, italic || c.Data == "i" || c.Data == "a", ut)
		}
	}
}

var (
	// «Holb.Kandst.», «HavebrL.», «MO.»: ei kjelda, og ikkje tydingi.
	odsSource = regexp.MustCompile(
		`(^|[.):;]\s*)\d?\p{Lu}[\p{L}&]*\.(\s*$|[\p{Lu}(\d]|` +
			`\s\p{Lu}?\d|\s\p{Lu}[\p{L}&]*\.)`)
	odsJf = regexp.MustCompile(
		`\s*\(\s*(?:jf\.|se |sml\.|smlgn\.)[^()]*\)`)
	odsLead  = regexp.MustCompile(`([.:])\s*\([^()]{1,25}\)$`)
	odsTail  = regexp.MustCompile(`\s+jf\.(?:\s*(?:bet|u)\.)?$`)
	odsSpace = regexp.MustCompile(`\s+([.,;:)])|(\()\s+`)

	// Parentesar som berre nemner kjeldor: «(Junge.308. Feilb.)».
	odsSources = regexp.MustCompile(
		`\s*\(\p{Lu}[\p{L}&]*\.(?:[\p{Lu}\d]|\()?[^()]*` +
			`(?:\([^()]*\)[^()]*)*\)`)
	// Merkelappar, og ikkje tydingar: «i egl. bet.», «i sammenligninger.»
	odsLabel = regexp.MustCompile(`(?i)^(?:[^;:]{0,70}[\s(])?(?:bet|anv|` +
		`ssgr|sammenligning(?:er)?|talem|alm|udtr|forb|ordspr|best|` +
		`forhold|obj|adv|adj|præp|pass|gen|subst|substantivisk|` +
		`adjektivisk|ent|flt|overf|billedl|egl|uegl)[.)]*$`)
	// Slutten av det kursive ordet som stend i vanleg skrift i tydingi.
	odsStop = regexp.MustCompile(`[.)]+\s+\pL`)

	// Ord som peikar framyver: stend eit av deim sist, vantar resten.
	odsOpen = strings.Fields("m. ell. jf. i om d. s. ml. af fx som og " +
		"til for ved en et den det de udtr. forb. talem. sa. smst. " +
		"især is. ofte ogs. spec. (") // «talem.» er berre ein merkelapp
)

// odsMeaning les tydingi fremst i runs, eller gjev ein tom streng naar ho
// ikkje er heil: «i forkortede udtr. som:» er berre inngangen til sitati.
func odsMeaning(runs []run) string {
	var b strings.Builder
	for _, r := range runs {
		text := b.String()
		if !r.italic && strings.ContainsFunc(r.text, unicode.IsLetter) &&
			strings.Count(text, "(") <= strings.Count(text, ")") {
			if odsWhole(text) {
				break // eit sitat
			}
			if p := odsStop.FindStringIndex(r.text); p != nil {
				_, n := utf8.DecodeLastRuneInString(r.text[:p[1]])
				b.WriteString(r.text[:p[1]-n])
				break
			}
		}
		b.WriteString(r.text)
	}
	text := oneLine(b.String())
	// Ei stjerna er vers, og «(han)» sist er fyrste ordet i eit sitat.
	if i := strings.IndexAny(text, "*|"); i >= 0 {
		text = text[:i]
	}
	text = odsSources.ReplaceAllString(text, "")
	text = odsJf.ReplaceAllString(text, "")
	text = odsLead.ReplaceAllString(strings.TrimSpace(text), "$1")
	text = odsTail.ReplaceAllString(text, "")
	text = withoutSources(text)
	text = odsSpace.ReplaceAllString(oneLine(text), "$1$2")
	text = strings.ReplaceAll(text, "(, ", "(")
	if t := strings.TrimRight(text, "."); len(text)-len(t) > 1 {
		text = t + "."
	}
	text = strings.TrimSpace(strings.TrimRight(text, " –"))
	if !odsWhole(text) || odsLabel.MatchString(text) ||
		strings.Count(text, "(") != strings.Count(text, ")") {
		return ""
	}
	return strings.TrimRight(text, " :;,")
}

// withoutSources kuttar der den fyrste kjelda tek til.
func withoutSources(text string) string {
	for _, p := range odsSource.FindAllStringIndex(text, -1) {
		before := text[:p[0]]
		if strings.Count(before, "(") > strings.Count(before, ")") {
			continue // «(efter Holb.)»
		}
		// Punktumet eller parentesen fyre høyrer til tydingi.
		return text[:p[0]+strings.IndexFunc(text[p[0]:],
			func(r rune) bool {
				return unicode.IsUpper(r) || unicode.IsDigit(r)
			})]
	}
	return text
}

// odsWhole segjer um text kann vera ei heil tyding.
func odsWhole(text string) bool {
	text = strings.TrimSpace(text)
	last, _ := utf8.DecodeLastRuneInString(text)
	if !strings.ContainsRune(".:;)", last) {
		return false
	}
	words := strings.Fields(strings.TrimRight(text, " :;,"))
	if len(words) == 0 || slices.Contains(odsOpen,
		strings.TrimLeft(words[len(words)-1], "(")) {
		return false
	}
	// «(dagl.)» og «jf.» aaleine er ingi tyding.
	return slices.ContainsFunc(words, func(w string) bool {
		return utf8.RuneCountInString(strings.TrimFunc(w,
			func(r rune) bool { return !unicode.IsLetter(r) })) > 2 &&
			!strings.HasSuffix(strings.TrimRight(w, "),:;"), ".") ||
			len(words) > 1 && !strings.HasPrefix(w, "(")
	})
}
