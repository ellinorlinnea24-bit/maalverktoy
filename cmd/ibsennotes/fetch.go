package main

// Kommentarane til Henrik Ibsens skrifter stend kvar paa si sida, og
// finst ikkje samla. Kvar sida vert henta éin gong og liggjande i mappa;
// tenaren deira fær aldri meir enn éi spyrjing paa nokre sekund.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	site    = "https://www.ibsen.uio.no/"
	pause   = 4 * time.Second
	hold    = 2 * time.Minute // etter eit svar som ikkje dugde
	maxFail = 5               // paa rad; daa gjev me oss
)

// client er nettlesaren me spyrr som.
const client = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
	"AppleWebKit/605.1.15 (KHTML, like Gecko) " +
	"Version/27.2 Safari/605.1.15"

// reAnchor er staden ein kommentar høyrer til.
var reAnchor = regexp.MustCompile(
	`<anchor type="lemma" xml:id="(ko[A-Za-z0-9_]+)"`)

type fetcher struct {
	http http.Client
	last time.Time
}

// text hentar teksten til eit stykke, og gjev id-ane til kommentarane.
// code er stykket hjaa deim: «Du», «PG».
func (f *fetcher) text(dir, code string) (ids []string, err error) {
	text, err := f.file(filepath.Join(dir, code+".xml"),
		"DRVIT_"+code+"%7C"+code+"ht.xml")
	for _, m := range reAnchor.FindAllSubmatch(text, -1) {
		ids = append(ids, string(m[1]))
	}
	return ids, err
}

// comments hentar kommentarane, og gjev talet paa deim som ligg her.
func (f *fetcher) comments(dir, code string, ids []string) (int, error) {
	for i, id := range ids {
		_, err := f.file(filepath.Join(dir, code, id+".html"),
			"KOMMDR_"+code+"%7C"+id+".html")
		if err != nil {
			return i, err
		}
		if (i+1)%50 == 0 {
			log.Printf("%s: %d av %d", code, i+1, len(ids))
		}
	}
	return len(ids), nil
}

// file er fila paa disken, eller sida henta og lagd der.
func (f *fetcher) file(path, page string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return data, err
	}
	for n := 1; ; n++ {
		data, err = f.get(site + page)
		if err == nil {
			break
		}
		log.Printf("%s: %v", page, err)
		if n == maxFail {
			return nil, err
		}
		time.Sleep(hold)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// Ei halv fil skal aldri sjaa ut som ei heil.
	if err := os.WriteFile(path+".new", data, 0o644); err != nil {
		return nil, err
	}
	return data, os.Rename(path+".new", path)
}

func (f *fetcher) get(address string) ([]byte, error) {
	time.Sleep(time.Until(f.last.Add(pause)))
	defer func() { f.last = time.Now() }()
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", client)
	res, err := f.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("svara %s", res.Status)
	}
	return io.ReadAll(res.Body)
}
