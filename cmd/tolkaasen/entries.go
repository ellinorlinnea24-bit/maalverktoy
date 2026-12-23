package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// The typography carries the structure. Every entry starts in the left
// margin with the headword in bold, the lines after it are indented, and
// old and foreign words are in italics.

type style uint8

const (
	bold style = 1 << iota
	italic
)

// styled is text with a style for every byte.
type styled struct {
	text  string
	style []style
}

func (s styled) from(i int) styled { return styled{s.text[i:], s.style[i:]} }
func (s styled) to(i int) styled   { return styled{s.text[:i], s.style[:i]} }

// add appends text, with every run of spaces made into one.
func (s *styled) add(text string, st style) {
	var b strings.Builder
	space := s.text == "" || strings.HasSuffix(s.text, " ")
	for _, r := range text {
		if r == ' ' || r == '\u00a0' || r == '\t' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	s.text += b.String()
	for len(s.style) < len(s.text) {
		s.style = append(s.style, st)
	}
}

// entry is one paragraph of the dictionary, and which part it stands in.
type entry struct {
	styled
	part string
}

// The three parts of the book that hold entries.
const (
	partMain     = ""
	partAddenda  = "Tillæg"
	partOldBooks = "ældre Skrifter"
)

const (
	marginLeft = 43 // where entries start
	indentLeft = 64 // where the lines after start, but not on every page
	headingMin = 25 // taller type than this is a heading
)

var (
	textLine = regexp.MustCompile(`^<text top="-?\d+" left="(-?\d+)"` +
		` width="-?\d+" height="(\d+)" font="\d+">(.*)</text>$`)
	tag = regexp.MustCompile(`</?[a-z][^>]*>`)
	// Someone once replaced «g. N» with «G.N» in the whole file, to mend
	// the abbreviation for Old Norse; «Berg. Nordl.» became
	// «BerG.Nordl.».
	brokenG = regexp.MustCompile(`(\p{Ll})G\.N`)
)

var runningHeads = map[string]bool{
	"Norsk Ordbog":        true,
	"Tillæg og Rettelser": true,
	"Enkelte Ord af ældre Skrifter og Ordsamlinger": true,
}

// readEntries joins the lines of the XML into entries. All before the
// heading «A.» is the preface.
func readEntries(xml string) []entry {
	var out []entry
	started, open := false, false
	part := partMain
	for _, line := range strings.Split(xml, "\n") {
		m := textLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		left, _ := strconv.Atoi(m[1])
		height, _ := strconv.Atoi(m[2])
		st := styleOf(m[3])
		text := html.UnescapeString(tag.ReplaceAllString(m[3], ""))
		text = brokenG.ReplaceAllString(text, "${1}g. N")
		bare := strings.TrimSpace(text)

		if height > headingMin {
			switch {
			case bare == "A.":
				started = true
			case strings.HasPrefix(bare, partAddenda):
				part = partAddenda
			case strings.HasPrefix(bare, "Enkelte Ord"):
				part = partOldBooks
			}
			open = false
			continue
		}
		if !started || (st&italic != 0 && runningHeads[bare]) {
			continue
		}
		if left == marginLeft && bare != "" {
			// A lone «[» marks a foreign word; the headword follows.
			if st&bold != 0 || bare == "[" {
				open = true
				out = append(out, entry{part: part})
			} else if part == partOldBooks {
				open = false // his remarks on the old books
			}
		}
		if !open {
			continue
		}
		e := &out[len(out)-1]
		if left <= indentLeft && !strings.HasSuffix(e.text, "-") {
			e.add(" ", 0) // most lines end in a space, but not all
		}
		e.add(text, st)
	}
	return out
}

func styleOf(markup string) style {
	var st style
	if strings.Contains(markup, "<b>") {
		st |= bold
	}
	if strings.Contains(markup, "<i>") {
		st |= italic
	}
	return st
}
