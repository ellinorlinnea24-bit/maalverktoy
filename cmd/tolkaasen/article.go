package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Etymon is the Old Norse word Aasen gives after «G.N.».
type Etymon struct {
	Ord         string   `json:"ord"`
	Hovudformer []string `json:"hovudformer,omitempty"`
}

// Article is one line of the NDJSON. slaaupp reads the same field names
// into aasenOrd in cmd/slaaupp/aasen.go; Bolk is extra.
type Article struct {
	ID          string   `json:"id"`
	Ord         string   `json:"ord"`
	Variantar   []string `json:"variantar,omitempty"`
	Homograf    int      `json:"homograf,omitempty"`
	Slag        string   `json:"slag"`
	Kjonn       string   `json:"kjønn,omitempty"`
	Uttale      string   `json:"uttale,omitempty"`
	Hovudformer []string `json:"hovudformer,omitempty"`
	Boying      string   `json:"bøying,omitempty"`
	Etymon      *Etymon  `json:"etymon,omitempty"`
	Maalfore    []string `json:"målføre,omitempty"`
	VisTil      string   `json:"vis_til,omitempty"`
	Tyding      string   `json:"tyding,omitempty"`
	Bolk        string   `json:"bolk,omitempty"`

	// note is what the description says that has no field of its own;
	// it goes first in Tyding.
	note string
}

const (
	noun    = "namnord"
	verb    = "gjerningord"
	unknown = "ukjend"
)

const classWord = `(?:v\.? ?a\.|v\.? ?n\.|v\.|` +
	`a?adje?[.,]|ajd\.|adj\b|ad\.|adv\.|m ?\.|f\.|n\.|` +
	`pl\.|præp[.,]|conj\.|u?bst\. pron\.|pron\.|num\.|Talord\b|` +
	`Udraabsord\b|[Ii]nterj(?:\.|ection\b)|` +
	`part(?:ic)?\.|part\b)`

var (
	class = regexp.MustCompile(`^\(?(?:som )?` + classWord +
		`(?:,? ?(?:(?:og|el\.|eller) )?\(?(?:` + classWord +
		`|a\.)\)?)*\)?`)
	separator = regexp.MustCompile(`^[\s,.:;]+`)
	homograph = regexp.MustCompile(`^(\d{1,2}), ?`)
	joiner    = regexp.MustCompile(`^,? ?(?:og|el\.|eller) $`)
	// (oo), (i’), (o’, oo), (kj): how a letter in the headword sounds.
	soundMark = regexp.MustCompile(`^\(((?:(?:ee|ii|oo|uu|yy|øø|ææ|kj|gj|` +
		`[aeiouyæø][’'])(?:, | og |\)))+)`)
	number    = regexp.MustCompile(`^\d{1,2}$`)
	paren     = regexp.MustCompile(`^\(([^()]*)\)`)
	wordOnly  = regexp.MustCompile(`^[\p{L}’'-]+$`)
	plainAlso = regexp.MustCompile(
		`^[ ,]*(?:el[.:]|eller|og) (-?[\p{L}’]+)`)
	crossRef   = regexp.MustCompile(`^(?:s\. |see )([^.;:(]+)`)
	lateRef    = regexp.MustCompile(`^[^.]*[;,] (?:s\.|see) ([^.;:(]+)\.?$`)
	equalRef   = regexp.MustCompile(`^= ([\p{L}-]+)\.?$`)
	weakStart  = regexp.MustCompile(`^(?:r|er|ar|e?st|ast)(?:[,;:? ]|$)`)
	vowelNote  = regexp.MustCompile(`^[aeiouyæø]{1,2}[’']?$`)
	addition   = regexp.MustCompile(`^(?:[–-] |[2-9]\) )`)
	otherForms = regexp.MustCompile(`[,;]? (?:eller|el\.|ogs\.|ogsaa)[: ]`)
	refClass   = regexp.MustCompile(`,? ?(?:\d|[mfnv]|adj|adv|Side \d+)$`)
	alsoWord   = regexp.MustCompile(`^(?:og|el\.|eller) `)
	brackets   = regexp.MustCompile(` ?\[[^\]]*\]`)
	silent     = regexp.MustCompile(`^(.*\p{L})\((\p{L}+)\)(\p{L}*)$`)
)

// parseBook turns entries into articles, in the order of the book. What
// the addenda say about a word already there goes into its article.
func parseBook(entries []entry) []*Article {
	var out []*Article
	byWord := map[string][]*Article{}
	for i, e := range entries {
		found := parseEntry(e)
		if len(found) == 0 {
			continue
		}
		head := found[0]
		if e.part == partAddenda && addition.MatchString(head.Tyding) {
			if a := onlyMatch(byWord[head.Ord], head); a != nil {
				a.Tyding = strings.TrimSpace(a.Tyding + " – Tillæg: " +
					strings.TrimLeft(head.Tyding, "–- "))
				found = found[1:]
			}
		}
		for j, a := range found {
			a.ID = fmt.Sprintf("%05d", i+1)
			if a != head {
				a.ID += fmt.Sprintf(".%d", j+1)
			} else if e.part == partMain {
				byWord[a.Ord] = append(byWord[a.Ord], a)
			}
			a.Bolk = e.part
			out = append(out, a)
		}
	}
	return out
}

// onlyMatch finds the one article an addition belongs to; nil when there
// is none, or several to choose between.
func onlyMatch(candidates []*Article, add *Article) *Article {
	var hit *Article
	for _, a := range candidates {
		if add.Slag != unknown && add.Slag != a.Slag ||
			add.Kjonn != "" && add.Kjonn != a.Kjonn {
			continue
		}
		if hit != nil {
			return nil
		}
		hit = a
	}
	return hit
}

// parseEntry gives the article of the headword first, then one for each
// word explained inside it, such as «– Hushjelp, f.» under «Hus».
func parseEntry(e entry) []*Article {
	s := e.styled
	s = s.from(len(s.text) - len(strings.TrimLeft(s.text, " [")))
	s = s.to(len(strings.TrimRight(s.text, " ]")))
	head, rest := parseHead(s)
	if head == nil {
		return nil
	}
	subs := findSubs(rest, head)
	own := rest
	if len(subs) > 0 {
		own = rest.to(subs[0].start)
	}
	head.Etymon = findEtymon(own, head.Ord)
	head.Maalfore = findPlaces(own)
	setMeaning(head, rest.text)

	out := []*Article{head}
	for i, sub := range subs {
		end := len(rest.text)
		if i+1 < len(subs) {
			end = subs[i+1].start
		}
		body := rest.to(end).from(sub.bodyStart)
		if j := strings.Index(body.text, " – "); j >= 0 {
			body = body.to(j)
		}
		a := sub.article
		a.Etymon = findEtymon(body, a.Ord)
		a.Maalfore = findPlaces(body)
		setMeaning(a, trimLead(body.text))
		if a.VisTil == "" {
			a.VisTil = head.Ord
		}
		out = append(out, a)
	}
	return out
}

// parseHead reads the headword and all that describes it, up to where the
// explanation starts.
func parseHead(s styled) (*Article, styled) {
	words, i := boldWords(s)
	if len(words) == 0 {
		return nil, s
	}
	a := &Article{Ord: words[0], Slag: unknown}
	a.addVariants(words[1:]...)
	if m := silent.FindStringSubmatch(a.Ord); m != nil {
		a.Ord = m[1] + m[2] + m[3]
		a.addVariants(m[1] + m[3])
	}
	if strings.Contains(a.Ord, "-") {
		a.addVariants(joinHyphens(a.Ord))
	}
	s = s.from(i)
	for {
		if n := a.readPart(s); n > 0 {
			s = s.from(n)
			continue
		}
		// «Lugar (med Tonen paa a), m.»: the remark goes on into the
		// explanation.
		if n := remarkBeforeClass(s, a); n > 0 {
			a.note += s.text[:n] + " "
			s = s.from(n)
			continue
		}
		break
	}
	return a, s
}

// readPart reads one piece of the description and says how long it is; 0
// when the explanation has begun.
func (a *Article) readPart(s styled) int {
	// «Lid, el. Led» and «Storr og Storrbrot».
	if a.Slag == unknown {
		if i := nextBold(s); i > 0 && joiner.MatchString(s.text[:i]) {
			words, n := boldWords(s.from(i))
			a.addVariants(words...)
			return i + n
		}
	}
	if n := a.readPlainVariant(s.text); n > 0 {
		return n
	}
	if m := separator.FindString(s.text); m != "" {
		return len(m)
	}
	if m := soundMark.FindStringSubmatch(s.text); m != nil {
		if a.Uttale == "" {
			a.Uttale = strings.TrimSuffix(m[1], ")")
		}
		return len(m[0])
	}
	if a.Slag == unknown {
		if m := class.FindString(s.text); m != "" {
			// «(m.) » has both parens, «m. (f.» would lack one.
			if strings.Count(m, "(") == strings.Count(m, ")") {
				a.Slag, a.Kjonn = readClass(m)
				return len(m)
			}
		}
	}
	if m := homograph.FindStringSubmatch(s.text); m != nil &&
		a.Homograf == 0 {
		a.Homograf, _ = strconv.Atoi(m[1])
		return len(m[0])
	}
	if m := paren.FindStringSubmatch(s.text); m != nil {
		if a.readParen(m[1]) || a.readSpoken(m[1], s.text[len(m[0]):]) {
			return len(m[0])
		}
	}
	return 0
}

// classFollows says whether only punctuation stands before a word class.
func classFollows(text string) bool {
	return class.MatchString(strings.TrimLeft(text, " ,"))
}

// readPlainVariant reads «skaa, el. skaaa, v.n.», in plain type.
func (a *Article) readPlainVariant(text string) int {
	m := plainAlso.FindStringSubmatch(text)
	if a.Slag != unknown || m == nil ||
		!strings.HasPrefix(text[len(m[0]):], ",") ||
		!classFollows(text[len(m[0]):]) {
		return 0
	}
	if v, ok := strings.CutPrefix(m[1], "-"); ok {
		a.addVariants(swapEnding(a.Ord, v))
	} else {
		a.addVariants(m[1])
	}
	return len(m[0])
}

// readSpoken reads «Gonga (Gaanga), f.», where the parenthesis tells how
// the word is spoken, and «busetja (seg), v.a.».
func (a *Article) readSpoken(in, after string) bool {
	if a.Slag != unknown || !wordOnly.MatchString(in) ||
		!classFollows(after) {
		return false
	}
	if in == "seg" {
		a.addVariants(a.Ord + " seg")
		return true
	}
	if a.Uttale != "" {
		a.Uttale += ", "
	}
	a.Uttale += in
	return true
}

func remarkBeforeClass(s styled, a *Article) int {
	m := paren.FindString(s.text)
	if a.Slag != unknown || m == "" || !classFollows(s.text[len(m):]) {
		return 0
	}
	return len(m)
}

// readParen reads variants «(-ig)», «(el. snjovutt)», the forms of a verb
// «(er, te)», «(fer, for, faret)» and the plural «(Fl. Augo)».
func (a *Article) readParen(in string) bool {
	in = strings.TrimSpace(in)
	if a.Homograf == 0 && number.MatchString(in) {
		a.Homograf, _ = strconv.Atoi(in)
		return true
	}
	if a.Slag == unknown {
		v := strings.TrimPrefix(strings.TrimPrefix(in, "el. "), "eller ")
		switch {
		case strings.HasPrefix(v, "-") && wordOnly.MatchString(v):
			a.addVariants(swapEnding(a.Ord, v[1:]))
			return true
		case v != in && wordOnly.MatchString(v):
			a.addVariants(v)
			return true
		}
		return false
	}
	if v := alsoWord.ReplaceAllString(in, ""); v != in {
		if a.Slag == noun && class.FindString(v) == v {
			_, g := readClass(v)
			a.Kjonn += "/" + g
			return true
		}
		if wordOnly.MatchString(v) && !strings.HasPrefix(v, "-") {
			a.addVariants(v)
			return true
		}
	}
	if a.Boying != "" {
		return false
	}
	if a.Slag == noun && strings.HasPrefix(in, "Fl. ") {
		a.Boying = in
		return true
	}
	if a.Slag != verb {
		return false
	}
	// «vera (er, var, voret)» starts like the endings «er, te», but has
	// three forms.
	if weakStart.MatchString(in) &&
		(len(splitForms(in)) != 3 || otherForms.MatchString(in)) {
		a.Boying = "veikt"
		// «r, dde; eller: døyr, do, daaet» has two sets of forms.
		// Only the first can stand in the list.
		if i := otherForms.FindStringIndex(in); i != nil {
			a.Boying += " (" + in + ")"
			in = in[:i[0]]
		}
		a.Hovudformer = splitForms(in)
		return true
	}
	// «søv, sov, sovet; nogle St. søv, svav»
	in = brackets.ReplaceAllString(in, "")
	in, other, _ := strings.Cut(in, ";")
	forms := splitForms(in)
	for _, f := range forms {
		if !wordOnly.MatchString(f) {
			return false
		}
	}
	if len(forms) != 2 && len(forms) != 3 {
		return false
	}
	if other = strings.TrimSpace(other); other != "" &&
		!vowelNote.MatchString(other) {
		a.note += "(" + other + ") "
	}
	a.Hovudformer = forms
	a.Boying = "sterkt"
	if strings.HasSuffix(forms[1], "e") {
		a.Boying = "veikt" // gjorde, talde: the dental ending
	}
	return true
}

// splitForms splits «skrid, skreid, skridet, i’» and leaves out the note
// on the vowel at the end.
func splitForms(in string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(in, func(r rune) bool {
		return r == ',' || r == ';'
	}) {
		f = strings.TrimSpace(f)
		if f == "" || (len(out) > 0 && vowelNote.MatchString(f)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// readClass maps Aasen's abbreviations to the names slaaupp knows.
func readClass(s string) (slag, gender string) {
	s = strings.Trim(s, "()")
	switch {
	case strings.HasPrefix(s, "v"):
		return verb, ""
	case strings.HasPrefix(s, "adj"), strings.HasPrefix(s, "part"),
		strings.HasPrefix(s, "aadj"), strings.HasPrefix(s, "ajd"),
		s == "ad.":
		return "kjenneord", ""
	case strings.HasPrefix(strings.TrimPrefix(s, "som "), "adv"):
		return "biord", ""
	case strings.HasPrefix(s, "præp"):
		return "preposisjon", ""
	case strings.HasPrefix(s, "conj"):
		return "bindeord", ""
	case strings.Contains(s, "pron"):
		return "pronomen", ""
	case strings.HasPrefix(s, "num"), strings.HasPrefix(s, "Talord"):
		return "talord", ""
	case strings.HasPrefix(strings.ToLower(s), "interj"),
		strings.HasPrefix(s, "Udraabsord"):
		return "interjeksjon", ""
	}
	var g []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		switch w {
		case "m":
			g = append(g, "hankjønn")
		case "f":
			g = append(g, "hokjønn")
		case "n":
			g = append(g, "inkjekjønn")
		}
	}
	return noun, strings.Join(g, "/")
}

// setMeaning stores the explanation, and what it points to when it is a
// cross-reference.
func setMeaning(a *Article, text string) {
	text = strings.TrimSpace(text)
	if m := crossRef.FindStringSubmatch(text); m != nil {
		// «see» is a verb too: «see med bistre Blik».
		ref := cleanRef(m[1])
		if ref != "" && (text[0] == 's' && text[1] == '.' ||
			!strings.Contains(ref, " ")) {
			a.VisTil = ref
			text = strings.TrimLeft(text[len(m[0]):], " .;:")
		}
	} else if m := lateRef.FindStringSubmatch(text); m != nil {
		a.VisTil = cleanRef(m[1])
	} else if m := equalRef.FindStringSubmatch(text); m != nil {
		a.VisTil = m[1]
	}
	a.Tyding = strings.TrimSpace(a.note + text)
	// Aasen writes nouns with a capital, and nothing else. A bare
	// cross-reference may point from an inflected form, so it stays out.
	r, _ := utf8.DecodeRuneInString(a.Ord)
	if a.Slag == unknown && text != "" && unicode.IsUpper(r) {
		a.Slag = noun
	}
}

// cleanRef gives the word referred to; "" for «s. d.» (see that word).
func cleanRef(s string) string {
	s = strings.Trim(refClass.ReplaceAllString(
		strings.Trim(s, " ,–"), ""), " ,")
	if s == "d" {
		return ""
	}
	return s
}

// sub is a word explained inside another entry.
type sub struct {
	start, bodyStart int
	article          *Article
}

// findSubs finds bold words followed by a word class. Bold words without
// one are dialect forms of the headword, and stay in the explanation.
func findSubs(s styled, head *Article) []sub {
	var out []sub
	for i := nextBold(s); i >= 0 && i < len(s.text); {
		at := s.from(i)
		a, body := parseHead(at)
		_, n := boldWords(at)
		if a != nil && isSub(a, body, s.text[:i], head) {
			start := len(at.text) - len(body.text)
			out = append(out, sub{i, i + start, a})
			n = start
		}
		if n == 0 {
			n = 1
		}
		j := nextBold(s.from(i + n))
		if j < 0 {
			break
		}
		i += n + j
	}
	return out
}

func isSub(a *Article, body styled, before string, head *Article) bool {
	dash := strings.HasSuffix(before, "– ")
	if a.Slag == unknown {
		return dash && crossRef.MatchString(body.text)
	}
	if a.Ord == head.Ord && !dash {
		return false
	}
	// «gomol, f.» under «gamall» is a form, and not a noun: those have
	// a capital.
	r, _ := utf8.DecodeRuneInString(a.Ord)
	return a.Ord != "" && unicode.IsUpper(r) == (a.Slag == noun)
}

// lead is what stands before the next word inside an entry.
var lead = regexp.MustCompile(`[ ,;.]*(?:\b(?:og|samt|el\.|eller|` +
	`Hertil|Heraf|Dertil|Hedder|Ligesaa|Saaledes|[Oo]gsaa|ogs\.|kaldet|` +
	`Andre St\.|Afvig\.|Desuden|i andet Kjøn)[ ,:]*)+$`)

func trimLead(s string) string {
	s = strings.TrimSpace(s)
	if t := lead.ReplaceAllString(s, ""); t != s {
		s = t
		if s != "" && !strings.HasSuffix(s, ".") {
			s += "."
		}
	}
	return strings.TrimSpace(s)
}

func nextBold(s styled) int {
	for i, r := range s.text {
		if s.style[i]&bold != 0 && r != ' ' && r != '–' {
			return i
		}
	}
	return -1
}

// boldWords reads the bold words s starts with, and how long they are. It
// stops at a parenthesis after a space, which may be bold by mistake.
func boldWords(s styled) (words []string, n int) {
	for n < len(s.text) && s.style[n]&bold != 0 {
		if n > 0 && s.text[n-1] == ' ' &&
			(s.text[n] == '(' || strings.HasPrefix(s.text[n:], "– ") ||
				strings.HasPrefix(s.text[n:], "s. ")) {
			break
		}
		n++
	}
	// «Skau(d)» may have its parenthesis in plain type.
	for _, w := range strings.Split(s.text[:n], ",") {
		w = strings.TrimPrefix(strings.TrimSpace(w), "St. ")
		w = strings.ReplaceAll(strings.Trim(w, " ,.:;!?[]“”"), "- ", "-")
		if w != "" && !strings.HasPrefix(w, "-") {
			words = append(words, w)
		}
	}
	return words, n
}

func (a *Article) addVariants(words ...string) {
next:
	for _, w := range words {
		if w == "" || w == a.Ord {
			continue
		}
		for _, v := range a.Variantar {
			if v == w {
				continue next
			}
		}
		a.Variantar = append(a.Variantar, w)
	}
}

// joinHyphens makes «Hus-kjering» into «Huskjering», as people type it.
func joinHyphens(s string) string {
	return strings.ReplaceAll(s, "-", "")
}

// swapEnding reads «Framsjo (-sjø)» as «Framsjø»: the ending goes in where
// its first letter stands in the word, when the lengths are about equal,
// and else over as many letters as it has.
func swapEnding(word, ending string) string {
	w, e := []rune(word), []rune(ending)
	best, off := len(w)-len(e), 3
	for i := range w {
		d := len(w) - i - len(e)
		if d < 0 {
			d = -d
		}
		if i > 0 && w[i] == e[0] && d < off {
			best, off = i, d
		}
	}
	if best <= 0 {
		return ending
	}
	return string(w[:best]) + ending
}
