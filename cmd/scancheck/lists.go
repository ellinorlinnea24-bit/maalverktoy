package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

// words er ei ordlista: kvar form med smaa bokstavar.
type words map[string]bool

// readList les ei ordlista. Pakken fraa Norsk ordbank (.tar.gz) hev alle
// bøygde former i ei tavla med namnet fullform…; elles er det ei fil med
// eitt ord per line, der det som stend etter «;» eller tabulator, ikkje er
// med. Er sti tom, er lista tom.
func readList(sti string) (words, error) {
	ut := words{}
	if sti == "" {
		return ut, nil
	}
	f, err := os.Open(sti)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !strings.HasSuffix(sti, ".tar.gz") {
		return ut, eachLine(f, func(l string) {
			ut.add(strings.FieldsFunc(l+";", func(r rune) bool {
				return r == ';' || r == '\t'
			}))
		})
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", sti, err)
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: no full-form list", sti)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sti, err)
		}
		if !strings.HasPrefix(path.Base(h.Name), "fullform") {
			continue
		}
		return ut, eachLine(t, func(l string) {
			if k := strings.Split(l, "\t"); len(k) > 3 {
				ut.add(k[2:3])
			}
		})
	}
}

// add legg til det fyrste av felti, um det er eit ord.
func (w words) add(k []string) {
	if len(k) > 0 {
		if o := strings.ToLower(strings.TrimSpace(k[0])); o != "" {
			w[o] = true
		}
	}
}

// eachLine les linone, òg dei som er skrivne i Latin-1.
func eachLine(r io.Reader, f func(string)) error {
	s := bufio.NewScanner(r)
	s.Buffer(nil, 1<<20)
	var rr []rune
	for s.Scan() {
		if utf8.Valid(s.Bytes()) {
			f(s.Text())
			continue
		}
		rr = rr[:0]
		for _, b := range s.Bytes() {
			rr = append(rr, rune(b))
		}
		f(string(rr))
	}
	return s.Err()
}
