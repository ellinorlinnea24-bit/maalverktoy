package main

// Kvar dei danske artiklane ligg. Dei er ikkje ein buffer lenger: ein
// artikkel vert henta éin gong, naar nokon slær upp ordet, og skal vera der
// for godt. Difor stend dei hjaa dei andre faste ordbokdataa, i mappa til
// fullformlista (SLAAUPP_ORDBANK) eller Aasen (SLAAUPP_AASEN).
//
// Fyrr laag dei i buffermappa. Tenaren kopierar deim derifraa naar han
// startar, og les kvar kopi att. Fyrst naar alle er rette, tek han den nye
// mappa i bruk. Den gamle vert aldri rørd.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// articleRoot er mappa ordnet-ddo og ordnet-ods ligg i; tom er
// buffermappa. Berre openArticles set henne, fyrr tenaren svarar nokon.
var articleRoot string

func (a article) folder() string { return "ordnet-" + a.book }

func (a article) file() string {
	root := articleRoot
	if root == "" {
		var err error
		if root, err = bufferMappa(); err != nil {
			return ""
		}
	}
	path, err := filI(root, a.folder(), a.id)
	if err != nil {
		return ""
	}
	return path
}

// dataFolder er mappa til dei faste dataa nokon hev peikt ut, eller tom.
func dataFolder() string {
	for _, s := range []string{ordbankVald, os.Getenv("SLAAUPP_ORDBANK"),
		aasenVald, os.Getenv("SLAAUPP_AASEN")} {
		if s = heimStig(s); s != "" && finstFil(s) {
			return filepath.Dir(s)
		}
	}
	return ""
}

// openArticles tek den faste mappa i bruk. Gjeng det ikkje, held me fram i
// buffermappa, og freistar att neste gong tenaren startar.
func openArticles() {
	to := dataFolder()
	from, err := bufferMappa()
	if to == "" || err != nil || to == from {
		log.Println("danske artiklar: i buffermappa")
		return
	}
	n, err := copyArticles(from, to)
	if err != nil {
		log.Println("danske artiklar: i buffermappa endaa:", err)
		return
	}
	articleRoot = to
	log.Printf("danske artiklar: i %s, %d kopierte no", to, n)
}

// copyArticles kopierar dei artiklane som ikkje alt er i to, og segjer kor
// mange. Ein feil tyder at ikkje alle er der.
func copyArticles(from, to string) (n int, err error) {
	for _, book := range []string{bookDDO, bookODS} {
		name := article{book: book}.folder()
		if err := writable(filepath.Join(to, name)); err != nil {
			return n, err
		}
		all, err := os.ReadDir(filepath.Join(from, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return n, err
		}
		for _, e := range all {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") {
				continue
			}
			done, err := copyArticle(filepath.Join(from, name, e.Name()),
				filepath.Join(to, name, e.Name()))
			if err != nil {
				return n, err
			}
			if done {
				n++
			}
		}
	}
	return n, nil
}

// copyArticle segjer nei naar det ikkje var noko aa gjera: artikkelen er der
// alt, eller den gamle fili er øydelagd og ordet lyt hentast paa nytt.
func copyArticle(from, to string) (bool, error) {
	if raw, err := osLes(to); err == nil && isArticle(raw) {
		return false, nil
	}
	raw, err := osLes(from)
	if err != nil {
		return false, err
	}
	if !isArticle(raw) {
		return false, nil
	}
	osSkriv(to, raw)
	got, err := osLes(to)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(got, raw) {
		return false, fmt.Errorf("%s vart ikkje lik %s", to, from)
	}
	return true, nil
}

// writable lagar mappa, og segjer um me fær skriva der: osSkriv tegjer.
func writable(folder string) error {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, ".ny-*")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}
