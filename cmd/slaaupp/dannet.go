package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var dannetKlient = nettklient()

// DanNet er det danske wordnettet — bygt paa Den Danske Ordbog av DSL og
// Københavns Universitet, gjeve ut under CC-BY-SA-4.0.
//
// Tydingane i DanNet er dei same som i Den Danske Ordbog, men meir enn
// helvti er avkorta etter kring femti teikn og endar paa «…». Dei vert
// aldri synte. Dei heile kjem or artikkelen (ordnet.go), og dei DanNet hev
// heile, stend der til han er henta.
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

// sokDanNet finn tydingarne eit dansk ord hev, dei som er heile. pending
// segjer at artikkelen kann koma: er noko avkorta daa, gjev han ingen ting.
// Elles stod ei bitydning aaleine, og «orm» var berre agn paa ein krok.
func sokDanNet(ctx context.Context, ord string,
	pending bool) ([]dannetTyding, error) {
	stigar, err := dannetKlar(ctx)
	if err != nil {
		return nil, err
	}
	// words.csv:  word-id, form, ordklasse, type
	words, err := tableOf(stigar["words.csv"], csvRows(2), 0, 1)
	if err != nil {
		return nil, err
	}
	// senses.csv:  sense-id, synset-id, word-id, …
	senses, err := tableOf(stigar["senses.csv"], csvRows(3), 1, 2)
	if err != nil {
		return nil, err
	}
	// examples.csv:  sense-id, døme
	examples, err := tableOf(stigar["examples.csv"], csvRows(2), 0)
	if err != nil {
		return nil, err
	}
	// synsets.csv:  synset-id, definisjon, ontologiske typar
	synsets, err := tableOf(stigar["synsets.csv"], csvRows(2), 0)
	if err != nil {
		return nil, err
	}

	vaare := map[string]string{} // word-id -> ordklasse
	for _, i := range words.find(1, ord) {
		if f := words.row(i); len(f) > 2 {
			vaare[f[0]] = f[2]
		}
	}
	// Fyrst: kva synsett høyrer ordet vaart til, og under kva tyding-id.
	var mine, usage []int32
	for id := range vaare {
		mine = append(mine, senses.find(2, id)...)
	}
	slices.Sort(mine)             // rekkja i fila
	klasse := map[string]string{} // synset-id -> ordklasse
	tydingAv := map[string]string{}
	var orden []string
	for _, i := range mine {
		f := senses.row(i)
		if _, sedd := klasse[f[1]]; !sedd {
			klasse[f[1]] = vaare[f[2]]
			orden = append(orden, f[1])
		}
		if _, sedd := tydingAv[f[0]]; !sedd {
			usage = append(usage, examples.find(0, f[0])...)
		}
		tydingAv[f[0]] = f[1]
	}
	slices.Sort(usage)
	døme := map[string][]string{} // synset-id -> døme
	for _, i := range usage {
		f := examples.row(i)
		if d := strings.TrimSpace(f[1]); d != "" {
			s := tydingAv[f[0]]
			døme[s] = append(døme[s], d)
		}
	}

	cut := false
	var ut []dannetTyding
	for _, id := range orden {
		g := ""
		for _, i := range synsets.find(0, id) {
			g = strings.TrimSpace(synsets.row(i)[1])
		}
		if strings.HasSuffix(g, "…") {
			g, cut = "", true // den heile stend i artikkelen
		}
		d := døme[id]
		if g == "" && len(d) == 0 {
			continue
		}
		// Dei andre ordi i same synsettet er synonym.
		var syn []string
		sedd := map[string]bool{strings.ToLower(ord): true, "": true}
		for _, i := range senses.find(1, id) {
			f := ""
			for _, j := range words.find(0, senses.row(i)[2]) {
				f = words.row(j)[1]
			}
			if !sedd[strings.ToLower(f)] {
				sedd[strings.ToLower(f)] = true
				syn = append(syn, f)
			}
		}
		ut = append(ut, dannetTyding{
			ordklasse: dannetOrdklasse(klasse[id]),
			klassa:    lesKlassa(klasse[id]),
			gloss:     g,
			døme:      d,
			synonym:   syn,
		})
	}
	if cut && pending {
		return nil, nil
	}
	return ut, nil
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

	resp, err := dannetKlient.Do(req)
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
