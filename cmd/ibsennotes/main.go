// ibsennotes hentar ordforklaringane til Henrik Ibsens skrifter (UiO,
// CC BY-NC 4.0) til mappa his attmed stykki, som er utanfor git.
//
//	go run ./cmd/ibsennotes et-dukkehjem peer-gynt
//
// So vert det som vantar i TEI-en fraa DraCor, sett inn, og kvar
// forklaring knytt til staden sin, i mappa notes. -place gjer berre det,
// med det som alt er henta.
package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"path/filepath"
	"time"
)

// codes er namni paa stykki hjaa Henrik Ibsens skrifter.
var codes = map[string]string{
	"brand": "Br", "bygmester-solness": "BS",
	"catilina-1": "C1", "catilina-2": "C2",
	"de-unges-forbund": "UF", "en-folkefiende": "Fo",
	"et-dukkehjem": "Du", "fjeldfuglen": "Fj",
	"fru-inger-til-osteraad": "F1", "fru-inger-til-ostrat": "F2",
	"fruen-fra-havet": "FH", "gengangere": "Ge",
	"gildet-paa-solhoug": "G1", "gildet-pa-solhaug": "G2",
	"haermaendene-paa-helgeland": "H1",
	"haermaendene-pa-helgeland":  "H2",
	"hedda-gabler":               "HG", "hvide-heste": "Hv",
	"john-gabriel-borkman": "JG", "kejser-og-galilaeer": "KG",
	"kjaempehoien-1": "K1", "kjaempehoien-2": "K2",
	"kjaerlighedens-komedie": "KK", "kongs-emnerne": "KE",
	"lille-eyolf": "LE", "nar-vi-dode-vagner": "NV", "norma": "No",
	"olaf-liljekrans-1": "O1", "olaf-liljekrans-2": "O2",
	"olaf-liljekrans-3": "O3", "peer-gynt": "PG",
	"rosmersholm": "Ro", "rypen-i-justedal": "RJ",
	"samfundets-stotter": "SS", "sancthansnatten": "Sa",
	"svanhild": "Sv", "vildanden": "Vi",
}

func main() {
	dir := flag.String("dir", "bøker/ibsen", "mappa med stykki")
	only := flag.Bool("place", false, "hent ingen ting")
	flag.Parse()
	if *only {
		for _, play := range flag.Args() {
			placePlay(*dir, play)
		}
		return
	}
	f := &fetcher{http: http.Client{Timeout: time.Minute}}
	his := filepath.Join(*dir, "his")
	ids, total := map[string][]string{}, 0
	for _, play := range flag.Args() {
		if codes[play] == "" {
			log.Fatalf("ukjent stykke: %s", play)
		}
		var err error
		if ids[play], err = f.text(his, codes[play]); err != nil {
			log.Fatalf("%s: %v", play, err)
		}
		log.Printf("%s: %d kommentarar", play, len(ids[play]))
		total += len(ids[play])
	}
	log.Printf("%d kommentarar i alt", total)
	for _, play := range flag.Args() {
		n, err := f.comments(his, codes[play], ids[play])
		if err != nil {
			log.Fatalf("%s: stogga etter %d: %v", play, n, err)
		}
		log.Printf("%s: alle %d ligg her", play, n)
		placePlay(*dir, play)
	}
}

func placePlay(dir, play string) {
	n, err := fillPlay(dir, play, codes[play])
	if err == nil {
		log.Printf("%s: sette inn %d replikkar, %d linor og %d "+
			"anvisningar", play, n.speeches, n.lines, n.stages)
	} else if errors.Is(err, errManuscript) {
		log.Printf("%s: %v", play, err)
	} else {
		log.Fatalf("%s: %v", play, err)
	}
	c, err := place(dir, play, codes[play])
	if err != nil {
		log.Fatalf("%s: %v", play, err)
	}
	log.Printf("%s: %d av %d stend i teksti; %d fyre stykket, %d "+
		"ikkje henta, %d utan tekst, %d utan stad, %d etter fyrste "+
		"ordet", play, c.placed, c.all, c.front, c.missing, c.broken,
		c.unmatched, c.firstWord)
}
