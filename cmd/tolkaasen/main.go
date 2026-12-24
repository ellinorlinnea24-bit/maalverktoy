// tolkaasen parses Ivar Aasen's Norsk Ordbog (1873) into the NDJSON file
// slaaupp looks words up in. The source is the electronic edition of 1997
// as a PDF; see README.md for where to get it.
//
//	go run ./cmd/tolkaasen
//	go run ./cmd/tolkaasen -inn boki.pdf -ut aasen-tolka.ndjson
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	defaultIn  = "bøker/ordbok/norsk_ordbog_aasen.pdf"
	defaultOut = "bøker/ordbok/aasen-tolka.ndjson"
)

func main() {
	in := flag.String("inn", defaultIn,
		"the PDF, or the XML pdftohtml makes of it")
	out := flag.String("ut", defaultOut, "the NDJSON file to write")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "tolkaasen:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	src, err := readSource(in)
	if err != nil {
		return err
	}
	articles := parseBook(readEntries(src))
	if len(articles) == 0 {
		return fmt.Errorf("no articles in %s; is it the right PDF?", in)
	}
	if err := writeFile(out, articles); err != nil {
		return err
	}
	report(os.Stderr, articles)
	return nil
}

// readSource gives the XML text, running pdftohtml when it gets a PDF.
func readSource(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Ext(path), ".xml") {
		b, err := os.ReadFile(path)
		return string(b), err
	}
	cmd := exec.Command("pdftohtml", "-xml", "-i", "-stdout", path)
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("pdftohtml (from poppler): %w", err)
	}
	return string(b), nil
}

// writeFile writes to a temporary name first, so a running slaaupp never
// reads half a dictionary.
func writeFile(path string, articles []*Article) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "aasen-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, a := range articles {
		if err := enc.Encode(a); err != nil {
			f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// report prints how many articles there are of each kind, so a change in
// the parser that loses something can be seen.
func report(w io.Writer, articles []*Article) {
	n := map[string]int{}
	for _, a := range articles {
		n["slag "+a.Slag]++
		for name, has := range map[string]bool{
			"bolk " + a.Bolk: a.Bolk != "",
			"underord":       strings.Contains(a.ID, "."),
			"kjønn":          a.Kjonn != "",
			"etymon":         a.Etymon != nil,
			"sterkt verb":    a.Boying == "sterkt",
			"vis_til":        a.VisTil != "",
			"utan tyding":    a.Tyding == "" && a.VisTil == "",
		} {
			if has {
				n[name]++
			}
		}
	}
	names := make([]string, 0, len(n))
	for name := range n {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Fprintf(w, "%6d artiklar\n", len(articles))
	for _, name := range names {
		fmt.Fprintf(w, "%6d %s\n", n[name], name)
	}
}
