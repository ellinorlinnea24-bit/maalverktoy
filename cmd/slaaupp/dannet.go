package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// DanNet er det danske wordnettet — bygt paa Den Danske Ordbog av DSL og
// Københavns Universitet, gjeve ut under CC-BY-SA-4.0.
//
// Det er DanNet som gjev oss den danske tydingsteksti. Artikkelen paa
// ordnet.dk sjølv ligg bak ei botsperra, men definisjonarne i DanNet er
// dei same, med bruksdømi attaat — og dei ligg her paa harddisken.
//
// Merk: dette maa vera CSV-pakka frå dei nye utgjevingarne. Den gamle
// DanNet 2.2 paa clarin.dk hev definisjonarne avkorta etter kring femti
// teikn («den del af et bogbind der dækker bladenes sammenhæ ...»), og
// duger difor ikkje til aa lesa.
const dannetURL = "https://github.com/kuhumcst/DanNet/releases/latest/download/dannet-csv.zip"

// dannetFiler er dei fire filerne me treng. `relations.csv` og
// `inheritance.csv` (29 MB med yver- og undertydingar) lata me liggja —
// dei svara ikkje paa spursmaalet «kva tyder ordet».
var dannetFiler = map[string]string{
	"words.csv":    "dannet-words.csv",
	"senses.csv":   "dannet-senses.csv",
	"synsets.csv":  "dannet-synsets.csv",
	"examples.csv": "dannet-examples.csv",
}

// dannetMaksBolkar avgrensar kor mange tydingar eitt ord fær leggja fram.
const dannetMaksBolkar = 6

// dannetMaksDøme er kor mange bruksdøme kvar tyding fær visa.
const dannetMaksDøme = 3

// dannetTyding er eitt umgrip: forklaringi, dømi og dei jamgode ordi.
type dannetTyding struct {
	ordklasse string
	klassa    ordklassa
	gloss     string
	døme      []string
	synonym   []string
}

// sokDanNet finn alle tydingarne eit dansk ord hev.
func sokDanNet(ctx context.Context, ord string) ([]dannetTyding, error) {
	stigar, err := dannetKlar(ctx)
	if err != nil {
		return nil, err
	}

	// words.csv:  word-id, form, ordklasse, type
	vaare := map[string]string{} // word-id -> ordklasse
	if err := lesCSV(stigar["words.csv"], 3, func(f []string) {
		if jamnt(f[1], ord) {
			vaare[f[0]] = f[2]
		}
	}); err != nil {
		return nil, err
	}
	if len(vaare) == 0 {
		return nil, nil
	}

	// senses.csv:  sense-id, synset-id, word-id, …
	// Fyrst: kva synsett høyrer ordet vaart til, og under kva tyding-id.
	klasse := map[string]string{} // synset-id -> ordklasse
	tydingAv := map[string]string{}
	var orden []string
	if err := lesCSV(stigar["senses.csv"], 3, func(f []string) {
		kl, ja := vaare[f[2]]
		if !ja {
			return
		}
		if _, sedd := klasse[f[1]]; !sedd {
			klasse[f[1]] = kl
			orden = append(orden, f[1])
		}
		tydingAv[f[0]] = f[1]
	}); err != nil {
		return nil, err
	}
	if len(klasse) == 0 {
		return nil, nil
	}

	// So: kva andre ord ligg i dei same synsetti? Det er synonymi.
	jamgode := map[string][]string{} // synset-id -> word-id-ar
	if err := lesCSV(stigar["senses.csv"], 3, func(f []string) {
		if _, ja := klasse[f[1]]; ja {
			jamgode[f[1]] = append(jamgode[f[1]], f[2])
		}
	}); err != nil {
		return nil, err
	}
	vil := map[string]bool{}
	for _, idar := range jamgode {
		for _, id := range idar {
			vil[id] = true
		}
	}
	formAv := map[string]string{}
	if err := lesCSV(stigar["words.csv"], 2, func(f []string) {
		if vil[f[0]] {
			formAv[f[0]] = f[1]
		}
	}); err != nil {
		return nil, err
	}

	// examples.csv:  sense-id, døme
	døme := map[string][]string{} // synset-id -> døme
	if err := lesCSV(stigar["examples.csv"], 2, func(f []string) {
		if s, ja := tydingAv[f[0]]; ja && strings.TrimSpace(f[1]) != "" {
			døme[s] = append(døme[s], strings.TrimSpace(f[1]))
		}
	}); err != nil {
		return nil, err
	}

	// synsets.csv:  synset-id, definisjon, ontologiske typar
	gloss := map[string]string{}
	if err := lesCSV(stigar["synsets.csv"], 2, func(f []string) {
		if _, ja := klasse[f[0]]; ja {
			gloss[f[0]] = strings.TrimSpace(f[1])
		}
	}); err != nil {
		return nil, err
	}

	var ut []dannetTyding
	for _, id := range orden {
		g := gloss[id]
		d := døme[id]
		if g == "" && len(d) == 0 {
			continue
		}
		var syn []string
		sedd := map[string]bool{strings.ToLower(ord): true}
		for _, wid := range jamgode[id] {
			f := formAv[wid]
			if f == "" || sedd[strings.ToLower(f)] {
				continue
			}
			sedd[strings.ToLower(f)] = true
			syn = append(syn, f)
		}
		ut = append(ut, dannetTyding{
			ordklasse: dannetOrdklasse(klasse[id]),
			klassa:    dannetKlassa(klasse[id]),
			gloss:     g,
			døme:      d,
			synonym:   syn,
		})
	}
	return ut, nil
}

func dannetKlassa(s string) ordklassa {
	switch strings.ToLower(s) {
	case "noun":
		return klasseNamnord
	case "verb":
		return klasseGjerningord
	case "adjective":
		return klasseKjenneord
	case "adverb":
		return klasseBiord
	default:
		return klasseUkjend
	}
}

func dannetOrdklasse(s string) string {
	switch strings.ToLower(s) {
	case "noun":
		return "namnord"
	case "verb":
		return "gjerningord"
	case "adjective":
		return "kjenneord"
	case "adverb":
		return "bilegg"
	default:
		return strings.ToLower(s)
	}
}

// lesCSV gjeng gjenom ei komma-skild fil og kallar `paa` for kvar rad som
// hev minst so mange felt som venta.
func lesCSV(stig string, minst int, paa func([]string)) error {
	fil, err := os.Open(stig)
	if err != nil {
		return err
	}
	defer fil.Close()

	les := csv.NewReader(fil)
	les.FieldsPerRecord = -1 // radi hev ikkje alltid like mange felt
	les.LazyQuotes = true
	for {
		rad, err := les.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			// Ei einskild skakk rad skal ikkje velta heile uppslaget.
			continue
		}
		if len(rad) < minst {
			continue
		}
		paa(rad)
	}
}

// dannetKlar hentar pakka fyrste gongen og legg dei filerne me treng i
// buffermappa.
func dannetKlar(ctx context.Context) (map[string]string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return nil, err
	}

	stigar := map[string]string{}
	alle := true
	for inni, namn := range dannetFiler {
		s := filepath.Join(mappa, namn)
		stigar[inni] = s
		if fi, err := os.Stat(s); err != nil || fi.Size() == 0 {
			alle = false
		}
	}
	if alle {
		return stigar, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dannetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("henta DanNet: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DanNet-utgjevingi svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 128<<20))
	if err != nil {
		return nil, err
	}
	pakke, err := zip.NewReader(bytes.NewReader(raatt), int64(len(raatt)))
	if err != nil {
		return nil, fmt.Errorf("opna DanNet-pakka: %w", err)
	}

	for _, f := range pakke.File {
		namn, vil := dannetFiler[filepath.Base(f.Name)]
		if !vil {
			continue
		}
		if err := dannetSkrivUt(f, filepath.Join(mappa, namn)); err != nil {
			return nil, err
		}
	}
	for inni, s := range stigar {
		if fi, err := os.Stat(s); err != nil || fi.Size() == 0 {
			return nil, fmt.Errorf("fann ikkje %s i DanNet-pakka", inni)
		}
	}
	return stigar, nil
}

func dannetSkrivUt(f *zip.File, ut string) error {
	kjelde, err := f.Open()
	if err != nil {
		return err
	}
	defer kjelde.Close()

	mellombels := ut + ".nybygd"
	fil, err := os.Create(mellombels)
	if err != nil {
		return err
	}
	_, kopiFeil := io.Copy(fil, io.LimitReader(kjelde, 128<<20))
	lukk := fil.Close()
	if kopiFeil == nil {
		kopiFeil = lukk
	}
	if kopiFeil != nil {
		os.Remove(mellombels)
		return kopiFeil
	}
	return os.Rename(mellombels, ut)
}
