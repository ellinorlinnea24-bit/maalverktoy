package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

var nbKlient = nettklient()

// Nasjonalbiblioteket sitt DH-lab-API gjev konkordansar or digitaliserte
// bøker. Det er den einaste frie kjelda me hava funne til *nynorske*
// sitat — NAOB gjev dansk-norske, Svensk ordbok svenske, DanNet danske,
// men ingen av deim gjev landsmaal eller nynorsk.
//
// Framgangsmaaten er tvo steg: fyrst byggja eit korpus (ei liste yver
// bokidentar), so spyrja etter ordet inne i det korpuset.
const nbAPI = "https://api.nb.no/dhlab/"

// nbKorpusFil er der bokliste vert liggjande. Ho vert bygd ein gong;
// bøkerne skifta ikkje.
const nbKorpusFil = "nb-korpus.json"

// nbKorpusStorleik er kor mange bøker korpuset skal hava. Fleire gjev
// fleire treff, men gjer kvart uppslag tyngre — heile lista fylgjer med
// i kvar konkordans-førespurnad.
const nbKorpusStorleik = 400

// nbMaksSitat er kor mange treff me hentar per ord.
const nbMaksSitat = 12

// nbBok er ei bok i korpuset.
type nbBok struct {
	URN       string `json:"urn"`
	Tittel    string `json:"tittel"`
	Forfattar string `json:"forfattar"`
	Aar       string `json:"aar"`
	Slag      string `json:"slag"` // «dikt» eller «sitat»
}

// sokNb hentar nynorske sitat for ordet.
func sokNb(ctx context.Context, ord string) (Svar, error) {
	korpus, err := nbKorpus(ctx)
	if err != nil {
		return Svar{}, err
	}
	if len(korpus) == 0 {
		return Svar{Merknad: "korpuset er tomt"}, nil
	}

	sitat, err := nbKonkordans(ctx, korpus, ord)
	if err != nil {
		return Svar{}, err
	}
	if len(sitat) == 0 {
		return Svar{Merknad: "ingi treff i det nynorske korpuset"}, nil
	}

	b := Bolk{Yverskrift: fmt.Sprintf("nynorsk skjønnlitteratur  %s", dim(talPaa(len(sitat), "treff", "treff")))}
	u := nyttUppslag("nynorsk", "Nasjonalbiblioteket", ord, klasseUkjend, rangNynorsk)
	for i, s := range sitat {
		u.leggSitat(s)
		if i < 6 {
			b.Linor = append(b.Linor, "  "+dim("· ")+avkort(s.Tekst, 180)+dim(sitatKjelda(s)))
		}
	}
	// Uppslaget hev korkje former eller tydingar — berre sitat — so det
	// skal ikkje verta ei kolonna i matrisa. Sitati fylgja like fullt med.
	return Svar{Bolkar: []Bolk{b}, Uppslag: []Uppslag{*u}}, nil
}

// nbKorpus byggjer eller les boklista.
func nbKorpus(ctx context.Context) ([]nbBok, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return nil, err
	}
	stig := mappa + "/" + nbKorpusFil

	if b, err := os.ReadFile(stig); err == nil && len(b) > 0 {
		var korpus []nbBok
		if json.Unmarshal(b, &korpus) == nil && len(korpus) > 0 {
			return korpus, nil
		}
	}

	// Tvo korpus: lyrikk fyrst, so forteljing. Verselinjor er stuttare og
	// meir sjølvstendige enn romanprosa, og difor mykje betre aa lyfta
	// fram — det er ei diktlinja ein hugsar, ikkje ein replikk.
	var korpus []nbBok
	for _, b := range []struct {
		slag  string
		filt  map[string]any
		talet int
	}{
		{"dikt", map[string]any{"genres": "poetry"}, nbKorpusStorleik * 3 / 4},
		{"sitat", map[string]any{"literaryform": "Skjønnlitteratur"}, nbKorpusStorleik / 4},
	} {
		spurning := map[string]any{
			"doctype": "digibok", "lang": "nno",
			"limit": b.talet, "from_year": 1850, "to_year": 2000,
		}
		for k, v := range b.filt {
			spurning[k] = v
		}
		raatt, err := nbKall(ctx, "build_corpus", spurning)
		if err != nil {
			if len(korpus) > 0 {
				break // det me hev er betre enn inkje
			}
			return nil, err
		}
		korpus = append(korpus, nbTolkKorpus(raatt, b.slag)...)
	}
	if b, err := json.Marshal(korpus); err == nil {
		os.WriteFile(stig, b, 0o644)
	}
	return korpus, nil
}

// nbTolkKorpus les det kolonnevende svaret: {"urn":{"0":…}, "title":{…}}.
func nbTolkKorpus(raatt []byte, slag string) []nbBok {
	var kolonnor map[string]map[string]any
	if json.Unmarshal(raatt, &kolonnor) != nil {
		return nil
	}
	var nyklar []string
	for k := range kolonnor["urn"] {
		nyklar = append(nyklar, k)
	}
	sort.Slice(nyklar, func(i, j int) bool {
		a, _ := strconv.Atoi(nyklar[i])
		b, _ := strconv.Atoi(nyklar[j])
		return a < b
	})

	var ut []nbBok
	for _, k := range nyklar {
		urn := nbStreng(kolonnor["urn"][k])
		if urn == "" {
			continue
		}
		ut = append(ut, nbBok{
			URN:       urn,
			Tittel:    nbStreng(kolonnor["title"][k]),
			Forfattar: nbNamn(nbStreng(kolonnor["authors"][k])),
			Aar:       nbStreng(kolonnor["year"][k]),
			Slag:      slag,
		})
	}
	return ut
}

// nbKonkordans spør etter ordet inne i korpuset.
func nbKonkordans(ctx context.Context, korpus []nbBok, ord string) ([]Sitat, error) {
	if stig, _ := bufferFil("nb-sitat", ord); stig != "" {
		if b, err := os.ReadFile(stig); err == nil {
			var sitat []Sitat
			if len(b) == 0 {
				return nil, nil
			}
			if json.Unmarshal(b, &sitat) == nil {
				return sitat, nil
			}
		}
	}

	urnar := make([]string, 0, len(korpus))
	etter := make(map[string]nbBok, len(korpus))
	for _, b := range korpus {
		urnar = append(urnar, b.URN)
		etter[b.URN] = b
	}

	raatt, err := nbKall(ctx, "conc", map[string]any{
		"urns":   urnar,
		"query":  ord,
		"window": 26,
		"limit":  nbMaksSitat,
	})
	if err != nil {
		return nil, err
	}

	var svar struct {
		URN  map[string]string `json:"urn"`
		Conc map[string]string `json:"conc"`
	}
	if err := json.Unmarshal(raatt, &svar); err != nil {
		return nil, fmt.Errorf("tolka konkordansen: %w", err)
	}

	var nyklar []string
	for k := range svar.Conc {
		nyklar = append(nyklar, k)
	}
	sort.Slice(nyklar, func(i, j int) bool {
		a, _ := strconv.Atoi(nyklar[i])
		b, _ := strconv.Atoi(nyklar[j])
		return a < b
	})

	var ut []Sitat
	for _, k := range nyklar {
		tekst := nbReins(svar.Conc[k])
		if tekst == "" {
			continue
		}
		bok := etter[svar.URN[k]]
		slag := bok.Slag
		if slag == "" {
			slag = "sitat"
		}
		ut = append(ut, Sitat{
			Maal:      "nynorsk",
			Tekst:     tekst,
			Forfattar: bok.Forfattar,
			Verk:      bok.Tittel,
			Aar:       bok.Aar,
			Slag:      slag,
		})
	}
	if stig, _ := bufferFil("nb-sitat", ord); stig != "" {
		if b, err := json.Marshal(ut); err == nil {
			os.WriteFile(stig, b, 0o644)
		}
	}
	return ut, nil
}

func nbKall(ctx context.Context, sti string, kropp map[string]any) ([]byte, error) {
	raa, err := json.Marshal(kropp)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, nbAPI+sti, bytes.NewReader(raa))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", nettNamn)

	resp, err := nbKlient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nettfeil: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api.nb.no svara %s paa %s", resp.Status, sti)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func nbStreng(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.Itoa(int(t))
	case nil:
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// nbNamn snur «Ødegård , Knut» til «Knut Ødegård». Fleire forfattarar er
// skilde med skraastrek; me tek den fyrste.
func nbNamn(s string) string {
	if i := strings.Index(s, "/"); i > 0 {
		s = s[:i]
	}
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ","); i > 0 {
		etter := strings.TrimSpace(s[i+1:])
		fyre := strings.TrimSpace(s[:i])
		if etter != "" && fyre != "" {
			return etter + " " + fyre
		}
	}
	return s
}

// nbReins tek OCR-teksti or konkordansen og gjer henne lesande.
func nbReins(s string) string {
	s = reinsHTML(s)
	// Konkordansen byrjar og endar gjerne midt i ei setning; ellipsane
	// er med i teksti frå APIet, men mellomromi kring teiknsetjingi er
	// or lava av OCR-en.
	for _, t := range []string{" ,", " .", " ;", " :", " !", " ?"} {
		s = strings.ReplaceAll(s, t, t[1:])
	}
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "..."))
	// Replikkstrek fremst kolliderer med streken me set fyre kjelda.
	s = strings.TrimSpace(strings.TrimLeft(s, "—–- "))
	return strings.TrimSpace(s)
}
