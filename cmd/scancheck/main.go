// scancheck leitar etter skannefeil i bøkene: ord som ikkje finst, men som
// vert eit ord naar ein byter dei bokstavane ei skanning plar blanda, set
// inn eit mellomrom eller tek burt ein bindestrek. Han rettar ingen ting.
//
//	scancheck -list nb=nob.tar.gz -list nn=nno.tar.gz -out mappe *.zip
//
// Bøkene er pakkane lesaren gjev paa /api/v1/books/<id>.zip, so kvar feil
// fær id-en til blokki han stend i. I mappa kjem ei tavla for kvar bok.
// Paa skjermen kjem berre tali: teksten i bøkene høyrer ikkje heime i ein
// logg.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"text/tabwriter"
)

func main() {
	log.SetFlags(0)
	var langs, paths []string
	flag.Func("list", "maal=fil, t.d. nb=ordbank.tar.gz; fleire gonger",
		func(v string) error {
			lang, sti, ok := strings.Cut(v, "=")
			if !ok {
				return fmt.Errorf("want lang=file")
			}
			langs, paths = append(langs, lang), append(paths, sti)
			return nil
		})
	out := flag.String("out", "", "mappa til tavlone")
	flag.Parse()
	if flag.NArg() == 0 || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(langs, paths, *out, flag.Args()); err != nil {
		log.Fatal(err)
	}
}

// each gjer f med kvar av dei, fleire um gongen, og held paa rekkja.
func each[A, B any](in []A, f func(A) (B, error)) ([]B, error) {
	ut, errs := make([]B, len(in)), make([]error, len(in))
	room := make(chan struct{}, 4)
	var w sync.WaitGroup
	for i, a := range in {
		w.Add(1)
		go func() {
			defer w.Done()
			room <- struct{}{}
			ut[i], errs[i] = f(a)
			<-room
		}()
	}
	w.Wait()
	return ut, errors.Join(errs...)
}

func run(langs, paths []string, out string, files []string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	read, err := each(paths, readList)
	if err != nil {
		return err
	}
	lists := map[string]words{}
	for i, l := range langs {
		lists[l] = read[i]
	}
	books, err := each(files, readBook)
	if err != nil {
		return err
	}
	c := newChecker(lists, books)
	found, _ := each(books, func(b *book) ([]finding, error) {
		return c.check(b), nil
	})
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "sure\tper 100k\tmaybe\twords\tlang\tbook")
	for i, b := range books {
		n, sure := 0, 0
		for _, bl := range b.blocks {
			n += len(bl.toks)
		}
		ff := found[i]
		order(ff)
		for _, f := range ff {
			if f.Sure {
				sure++
			}
		}
		err := write(filepath.Join(out, b.Id+".tsv"), ff)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d\t%.0f\t%d\t%d\t%s\t%s\n", sure,
			float64(sure)*1e5/float64(max(n, 1)), len(ff)-sure, n,
			b.Lang, b.Id)
	}
	return nil
}

var oneLine = strings.NewReplacer("\n", " ", "\t", " ")

func write(sti string, ff []finding) error {
	var s strings.Builder
	s.WriteString("sure\tkind\tblock\tnth\tword\tfix\tbefore\tafter\n")
	for _, f := range ff {
		fmt.Fprintf(&s, "%t\t%s\t%s\t%d\t%s\t%s\t%s\t%s\n", f.Sure,
			f.Kind, f.Block, f.Nth, f.Word, f.Fix,
			oneLine.Replace(f.Before), oneLine.Replace(f.After))
	}
	return os.WriteFile(sti, []byte(s.String()), 0o644)
}
