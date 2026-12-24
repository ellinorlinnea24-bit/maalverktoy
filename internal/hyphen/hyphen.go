// Package hyphen finds where the words in a text can be split at the end
// of a line. The rules are in vectors/hyphenation.json, which the phone
// reader has too, and SPEC.md says how they work.
package hyphen

import (
	"encoding/json"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"aasen/vectors"
)

// Rules is the hyphenation of one language.
type Rules struct {
	letters, vowels string
	// before and after are the fewest letters on each side of a break;
	// last is after for the last word of a text, so a paragraph does
	// not end with a line of two letters.
	shortest, before, after, last int
	// patterns has every pattern by its letters, and every start of one
	// with no digits, so a search knows when to stop.
	patterns   map[string][]byte
	exceptions map[string][]int
	words      map[string][]int
}

var nynorsk = sync.OnceValue(func() *Rules {
	r, err := parse(vectors.Hyphenation)
	if err != nil {
		panic("hyphenation.json: " + err.Error()) // it is built in
	}
	return r
})

// For is the rules for a language, or nil when we have none.
func For(lang string) *Rules {
	if lang == "nn" {
		return nynorsk()
	}
	return nil
}

func parse(raw []byte) (*Rules, error) {
	var f struct {
		Letters, Vowels               string
		Shortest, Before, After, Last int
		Patterns, Exceptions, Words   []string
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	r := &Rules{letters: f.Letters, vowels: f.Vowels,
		shortest: f.Shortest, before: f.Before, after: f.After,
		last:       f.Last,
		patterns:   map[string][]byte{},
		exceptions: map[string][]int{}, words: map[string][]int{}}
	for _, line := range f.Patterns {
		for _, p := range strings.Fields(line) {
			r.pattern(p)
		}
	}
	for to, list := range map[*map[string][]int][]string{
		&r.exceptions: f.Exceptions, &r.words: f.Words} {
		for _, w := range list {
			(*to)[strings.ReplaceAll(w, "-", "")] = hyphens(w)
		}
	}
	return r, nil
}

// pattern adds one pattern, like «.ad6le.»: the digits stand between the
// letters.
func (r *Rules) pattern(p string) {
	var letters []byte
	digits := []byte{0}
	for _, c := range p {
		if c >= '0' && c <= '9' {
			digits[len(digits)-1] = byte(c - '0')
			continue
		}
		letters = utf8.AppendRune(letters, c)
		digits = append(digits, 0)
		if _, ok := r.patterns[string(letters)]; !ok {
			r.patterns[string(letters)] = nil
		}
	}
	r.patterns[string(letters)] = digits
}

// hyphens is where the hyphens in w are, counted in letters.
func hyphens(w string) (at []int) {
	n := 0
	for _, c := range w {
		if c == '-' {
			at = append(at, n)
		} else {
			n++
		}
	}
	return at
}

// Breaks is every place in text where a line can end inside a word, as
// byte offsets, in order.
func (r *Rules) Breaks(text string) (at []int) {
	for i := 0; i < len(text); {
		c, n := utf8.DecodeRuneInString(text[i:])
		if !unicode.IsLetter(c) {
			i += n
			continue
		}
		end := i + n
		for end < len(text) {
			c, n := utf8.DecodeRuneInString(text[end:])
			if !unicode.IsLetter(c) {
				break
			}
			end += n
		}
		if !joined(text, i, end) {
			after := r.after
			if strings.IndexFunc(text[end:], unicode.IsLetter) < 0 {
				after = r.last
			}
			at = r.word(at, text[i:end], i, after)
		}
		i = end
	}
	return at
}

// joined says if the word is a part of something else: an address, a
// number, or a word the book splits itself.
func joined(text string, from, to int) bool {
	prev, n := utf8.DecodeLastRuneInString(text[:from])
	far, _ := utf8.DecodeLastRuneInString(text[:from-n])
	next, n := utf8.DecodeRuneInString(text[to:])
	beyond, _ := utf8.DecodeRuneInString(text[to+n:])
	return joins(prev, far) || joins(next, beyond)
}

func joins(c, beyond rune) bool {
	switch c {
	case '/', '\\', '@', '_', '\u00ad':
		return true
	case '.', ':':
		return unicode.IsLetter(beyond) || unicode.IsDigit(beyond)
	}
	return unicode.IsDigit(c) || unicode.IsMark(c)
}

// word adds the breaks in one word, which starts at byte from, with at
// least after letters behind each.
func (r *Rules) word(at []int, w string, from, after int) []int {
	n := utf8.RuneCountInString(w)
	if n < r.shortest {
		return at
	}
	lower := make([]byte, 0, len(w)+2)
	lower = append(lower, '.')
	for i, c := range w {
		l := unicode.ToLower(c)
		if i > 0 && l != c || !strings.ContainsRune(r.letters, l) {
			return at
		}
		lower = utf8.AppendRune(lower, l)
	}
	lower = append(lower, '.')
	breaks := r.letterBreaks(lower, n)
	i, letter := 0, 0
	for b := range w {
		for i < len(breaks) && breaks[i] < letter {
			i++
		}
		if i < len(breaks) && breaks[i] == letter &&
			letter >= r.before && letter <= n-after {
			at = append(at, from+b)
		}
		letter++
	}
	return at
}

// letterBreaks is the breaks in a word of n letters, counted in letters.
// dotted is the word with a dot at each end.
func (r *Rules) letterBreaks(dotted []byte, n int) []int {
	w := string(dotted[1 : len(dotted)-1])
	if e, ok := r.exceptions[w]; ok {
		return e
	}
	found := r.whole(w, r.byPattern(dotted, n))
	for end := len(w); end > 0; end-- {
		own, ok := r.words[w[:end]]
		if !ok {
			continue
		}
		return merge(own, found)
	}
	return found
}

// merge is our own breaks, and those of the others that are not right
// beside one of them.
func merge(own, others []int) (at []int) {
	for _, q := range others {
		for len(own) > 0 && own[0] < q-1 {
			at, own = append(at, own[0]), own[1:]
		}
		if len(own) == 0 || own[0] > q+1 {
			at = append(at, q)
		}
	}
	return append(at, own...)
}

// byPattern is Liang's method, as in TeX.
func (r *Rules) byPattern(dotted []byte, n int) (at []int) {
	digits := make([]byte, n+3)
	first := 0 // the letter the search starts at
	for i := 0; i < len(dotted); first++ {
		for j := i; j < len(dotted); {
			_, size := utf8.DecodeRune(dotted[j:])
			j += size
			p, ok := r.patterns[string(dotted[i:j])]
			if !ok {
				break
			}
			for k, d := range p {
				digits[first+k] = max(digits[first+k], d)
			}
		}
		_, size := utf8.DecodeRune(dotted[i:])
		i += size
	}
	for q := 1; q < n; q++ {
		if digits[q+1]%2 == 1 {
			at = append(at, q)
		}
	}
	return at
}

// whole leaves out the breaks around a piece that cannot stand alone: one
// letter, or no vowel.
func (r *Rules) whole(w string, breaks []int) (at []int) {
	letters := []rune(w)
	from, open := 0, true // open: the break at from can stand
	for i := 0; i <= len(breaks); i++ {
		to := len(letters)
		if i < len(breaks) {
			to = breaks[i]
		}
		piece := string(letters[from:to])
		good := to-from > 1 && strings.ContainsAny(piece, r.vowels)
		if from > 0 && open && good {
			at = append(at, from)
		}
		from, open = to, good
	}
	return at
}
