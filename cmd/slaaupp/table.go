package main

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// table er ei av dei danske listone i minnet, med register paa dei
// spaltone me leitar i. Fyrr las kvart uppslag filone fraa ende til annan
// ti gonger, og det tok 400 ms.
type table struct {
	rows []string // felti skilde med fieldSep
	by   map[int]*column
}

const fieldSep = "\x1f"

// column er registeret paa éi spalta: den fyrste radi for kvart ord, og
// for kvar rad den neste med same ordet.
type column struct {
	first map[string]int32
	next  []int32
}

var tables struct {
	sync.Mutex
	byPath map[string]func() (*table, error)
}

// tableOf les fila fyrste gongen nokon spyr etter henne. columns er dei
// spaltone ho skal kunna leitast i, og er dei same kvar gong.
func tableOf(path string, read func(string, func([]string)) error,
	columns ...int) (*table, error) {
	tables.Lock()
	if tables.byPath == nil {
		tables.byPath = map[string]func() (*table, error){}
	}
	get := tables.byPath[path]
	if get == nil {
		get = sync.OnceValues(func() (*table, error) {
			return readTable(path, read, columns)
		})
		tables.byPath[path] = get
	}
	tables.Unlock()
	t, err := get()
	if err != nil { // fila kann vera der neste gong
		tables.Lock()
		delete(tables.byPath, path)
		tables.Unlock()
	}
	return t, err
}

func readTable(path string, read func(string, func([]string)) error,
	columns []int) (*table, error) {
	t := &table{by: map[int]*column{}}
	if err := read(path, func(f []string) {
		t.rows = append(t.rows, strings.Join(f, fieldSep))
	}); err != nil {
		return nil, err
	}
	for _, c := range columns {
		k := &column{first: make(map[string]int32, len(t.rows)/2),
			next: make([]int32, len(t.rows))}
		// Baklengs, so radene kjem i same rekkja som i fila.
		for i := len(t.rows) - 1; i >= 0; i-- {
			word := strings.ToLower(field(t.rows[i], c))
			k.next[i] = -1
			if j, ok := k.first[word]; ok {
				k.next[i] = j
			}
			k.first[word] = int32(i)
		}
		t.by[c] = k
	}
	return t, nil
}

func field(row string, n int) string {
	for ; n > 0; n-- {
		_, row, _ = strings.Cut(row, fieldSep)
	}
	f, _, _ := strings.Cut(row, fieldSep)
	return f
}

// find gjev nummeret paa kvar rad der spalta c er word, i rekkja fraa
// fila. Store og smaa bokstavar er like.
func (t *table) find(c int, word string) (ut []int32) {
	k := t.by[c]
	i, ok := k.first[strings.ToLower(word)]
	for ; ok && i >= 0; i = k.next[i] {
		ut = append(ut, i)
	}
	return ut
}

func (t *table) row(i int32) []string {
	return strings.Split(t.rows[i], fieldSep)
}

// warmDanish les dei danske listone fyrr nokon spyr. Dei som ikkje er
// henta enno, ventar til fyrste uppslaget.
func warmDanish() {
	mappa, err := bufferMappa()
	if err != nil {
		return
	}
	for _, f := range []string{ddoBuffer, odsBuffer, flexikonBuffer,
		"dannet-words.csv"} {
		if !finstFil(filepath.Join(mappa, f)) {
			return
		}
	}
	_, _ = sokDansk(cachedOnly(context.Background()), "hus")
	aasenKeyNow()
}

// tsvRows les ei tab-skild fil med minst n felt i radi, og csvRows ei
// komma-skild.
func tsvRows(n int) func(string, func([]string)) error {
	return func(path string, row func([]string)) error {
		return lesRadar(path, n, row)
	}
}

func csvRows(n int) func(string, func([]string)) error {
	return func(path string, row func([]string)) error {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		r := csv.NewReader(file)
		r.FieldsPerRecord = -1 // radi hev ikkje alltid like mange felt
		r.LazyQuotes = true
		r.ReuseRecord = true
		for {
			f, err := r.Read()
			var bad *csv.ParseError
			switch {
			case err == io.EOF:
				return nil
			case errors.As(err, &bad):
				// Ei skakk rad skal ikkje velta uppslaget.
			case err != nil:
				return err
			case len(f) >= n:
				row(f)
			}
		}
	}
}
