// dracor hentar Ibsen-korpuset «ibs» fraa DraCor som TEI, eitt stykke
// i fila, til bøker/ibsen/. Tenaren les mappa ved oppstart.
//
//	go run ./cmd/dracor            # hentar dei som manglar
//	go run ./cmd/dracor -att       # hentar alle paa nytt
//
// Teksten er HISe (Henrik Ibsens skrifter, Senter for Ibsen-studiar,
// UiO, 2018), lisens CC BY-NC 4.0 etter teiHeader i kvar fil. DraCor
// merkjer korpuset CC0, men me fylgjer HIS. Mappa er utanfor git: om
// me kann leggja teksten ut att, er enno ikkje avgjort.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const api = "https://dracor.org/api/v1/corpora/"

type korpus struct {
	Plays []struct {
		Name  string `json:"name"`
		Title string `json:"title"`
	} `json:"plays"`
}

// gyldig er dei namna me tek imot som filnamn.
var gyldig = regexp.MustCompile(`^[a-z0-9-]+$`)

func main() {
	ut := flag.String("ut", "bøker/ibsen", "mappa stykka skal i")
	namn := flag.String("korpus", "ibs", "DraCor-korpuset")
	att := flag.Bool("att", false, "hent alle paa nytt")
	flag.Parse()

	if err := os.MkdirAll(*ut, 0o755); err != nil {
		log.Fatal(err)
	}
	klient := &http.Client{Timeout: 60 * time.Second}

	raatt, err := hent(klient, api+*namn)
	if err != nil {
		log.Fatalf("korpuslista: %v", err)
	}
	var k korpus
	if err := json.Unmarshal(raatt, &k); err != nil {
		log.Fatalf("korpuslista: %v", err)
	}
	indeks := filepath.Join(*ut, *namn+".json")
	if err := os.WriteFile(indeks, raatt, 0o644); err != nil {
		log.Fatal(err)
	}

	nye := 0
	for _, p := range k.Plays {
		if !gyldig.MatchString(p.Name) {
			log.Printf("hoppar yver «%s»: rart namn", p.Name)
			continue
		}
		fil := filepath.Join(*ut, p.Name+".xml")
		if _, err := os.Stat(fil); err == nil && !*att {
			continue
		}
		adr := fmt.Sprintf("%s%s/plays/%s/tei", api, *namn, p.Name)
		tei, err := hent(klient, adr)
		if err != nil {
			log.Printf("%s: %v", p.Name, err)
			continue
		}
		if err := os.WriteFile(fil, tei, 0o644); err != nil {
			log.Fatal(err)
		}
		nye++
		log.Printf("%-32s %7d byte  %s", p.Name, len(tei), p.Title)
		time.Sleep(300 * time.Millisecond) // ver snill med tenaren
	}
	log.Printf("%d stykke i korpuset, %d henta no, i %s",
		len(k.Plays), nye, *ut)
}

// hent gjer eit GET. Go pakkar upp gzip sjølv, so lenge me ikkje ber
// um det sjølve.
func hent(k *http.Client, adr string) ([]byte, error) {
	req, err := http.NewRequest("GET", adr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "maalvevet-dracor/1")
	svar, err := k.Do(req)
	if err != nil {
		return nil, err
	}
	defer svar.Body.Close()
	if svar.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", adr, svar.Status)
	}
	return io.ReadAll(svar.Body)
}
