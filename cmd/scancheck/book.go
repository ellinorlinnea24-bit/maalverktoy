package main

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"aasen/internal/bok"
)

// book er det av ei bok som trengst her: teksten i kvar blokk.
type book struct {
	Id, Lang string
	blocks   []block
}

type block struct {
	id, lang, text string
	toks           []token
}

// token er eit ord i ei blokk. lower er ordet med smaa bokstavar; start
// segjer um det opnar ei setning.
type token struct {
	word, lower string
	from, to    int // byte i teksten
	start       bool
}

// readBook les pakken lesaren gjev paa /api/v1/books/<id>.zip.
func readBook(sti string) (*book, error) {
	z, err := zip.OpenReader(sti)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", sti, err)
	}
	defer z.Close()
	var head struct{ Id, Lang string }
	if err := unpack(&z.Reader, "book.json", &head); err != nil {
		return nil, fmt.Errorf("%s: %w", sti, err)
	}
	b := &book{Id: head.Id, Lang: head.Lang}
	for n := 1; ; n++ {
		namn := "parts/a" + strconv.Itoa(n) + ".json"
		if _, err := z.Open(namn); err != nil {
			return b, nil
		}
		var d bok.Del
		if err := unpack(&z.Reader, namn, &d); err != nil {
			return nil, fmt.Errorf("%s: %w", sti, err)
		}
		for _, bl := range d.Blokker {
			b.add(bl.Id, cmp.Or(bl.Maal, b.Lang), bl.Tekst())
		}
	}
}

func unpack(z *zip.Reader, namn string, v any) error {
	f, err := z.Open(namn)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(v)
}

func (b *book) add(id, lang, text string) {
	if strings.TrimSpace(text) != "" {
		b.blocks = append(b.blocks, block{id, lang, text, split(text)})
	}
}

// Ord med bindestrek er eitt ord. Tal er med, for «1» stend stundom for l.
var reWord = regexp.MustCompile(
	`[\p{L}\p{M}\d]+(?:[-'’][\p{L}\p{M}\d]+)*`)

// stops er teikni som kann opna ei ny setning.
const stops = ".!?:«»“”\"–—\n"

func split(text string) (ut []token) {
	last := 0
	for _, m := range reWord.FindAllStringIndex(text, -1) {
		w := text[m[0]:m[1]]
		ut = append(ut, token{word: w, lower: strings.ToLower(w),
			from: m[0], to: m[1], start: len(ut) == 0 ||
				strings.ContainsAny(text[last:m[0]], stops)})
		last = m[1]
	}
	return ut
}

// capital segjer um ordet byrjar med stor bokstav.
func (t token) capital() bool {
	for _, r := range t.word {
		return unicode.IsUpper(r)
	}
	return false
}

// next er ordet n plassar burtanfor i same setningi, eller "".
func (b block) next(i, n int) string {
	if j := i + n; j >= 0 && j < len(b.toks) &&
		!b.toks[max(i, j)].start {
		return b.toks[j].lower
	}
	return ""
}
