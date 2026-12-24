package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var sprotinKlient = nettklient()

// Sprotin er den føroyske ordbokstenesta, og til no var føroysk berre
// ein jamning ISLEX gav oss — eit ord utan bøygning, utan tyding og utan
// døme. Sprotin gjev heile artikkelen.
//
// Sida byggjer trefflista med JS, so det tenaren sender segjer «Einki orð
// varð funnið» jamvel for ord som finst. Men JS-en spør eit endepunkt som
// svarar reint JSON, og det kann me spyrja beint:
//
//	/dictionary_search_json.php?DictionaryId=1&SearchFor=…
//
// Ordbok 1 er Føroysk orðabók, den einmaala. Ho gjev det fulle
// kasusparadigmet — fire fall, tvo tal, ubunde og bunde, seksten former
// — og tydingarne nummererte med dømi sine inni.
const (
	sprotinURL    = "https://sprotin.fo/dictionary_search_json.php"
	sprotinLenkje = "https://sprotin.fo/dictionaries?DictionaryId=1&SearchFor="
	// sprotinOrdbok 1 = Føroysk orðabók (fø–fø).
	sprotinOrdbok = "1"
	// sprotinMaksOrd er kor mange artiklar me visa.
	sprotinMaksOrd = 4
)

type sprotinSvar struct {
	Status string `json:"status"`
	Total  int    `json:"total"`
	Words  []struct {
		Id            int      `json:"Id"`
		SearchWord    string   `json:"SearchWord"`
		DisplayWord   string   `json:"DisplayWord"`
		InflectedForm []string `json:"InflectedForm"`
		Explanation   string   `json:"Explanation"`
		WordClass     string   `json:"WordClass"`
		Short         string   `json:"ShortInflectedForm"`
	} `json:"words"`
}

// sprotinFall er dei seksten formerne i den rekkjefylgdi Sprotin skriv
// deim: fyrst ubunde eintal og fleirtal i alle fire falli, so bunde.
//
//	bók bók bók bókar · bøkur bøkur bókum bóka
//	bókin bókina bókini bókarinnar · bøkurnar bøkurnar bókunum bókanna
var sprotinFall = []slot{
	eintUb, akkEintUb, datEintUb, genEintUb,
	fleirUb, akkFleirUb, datFleirUb, genFleirUb,
	eintBu, akkEintBu, datEintBu, genEintBu,
	fleirBu, akkFleirBu, datFleirBu, genFleirBu,
}

// sokSprotin slær ordet upp i Føroysk orðabók.
func sokSprotin(ctx context.Context, ord string) (Svar, error) {
	q := url.Values{
		"DictionaryId":                 {sprotinOrdbok},
		"DictionaryPage":               {"1"},
		"SearchFor":                    {ord},
		"SearchInflections":            {"1"},
		"SearchDescriptions":           {"0"},
		"Group":                        {""},
		"SkipOtherDictionariesResults": {"1"},
		"SkipSimilarWords":             {"1"},
		"WordId":                       {""},
	}
	svar := Svar{Lenkja: sprotinLenkje + url.QueryEscape(ord)}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sprotinURL+"?"+q.Encode(), nil)
	if err != nil {
		return svar, err
	}
	req.Header.Set("User-Agent", nettNamn)
	req.Header.Set("Accept", "application/json")
	res, err := sprotinKlient.Do(req)
	if err != nil {
		return svar, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return svar, fmt.Errorf("sprotin svara %s", res.Status)
	}

	var tolka sprotinSvar
	if err := json.NewDecoder(res.Body).Decode(&tolka); err != nil {
		return svar, err
	}
	if tolka.Status != "success" || len(tolka.Words) == 0 {
		svar.Merknad = "ikkje funne"
		return svar, nil
	}

	for i, w := range tolka.Words {
		if i >= sprotinMaksOrd {
			break
		}
		lemma := w.SearchWord
		if lemma == "" {
			lemma = w.DisplayWord
		}
		tydingar := sprotinTydingar(w.Explanation)
		klassa := sprotinKlassa(w.WordClass, w.Short, len(w.InflectedForm))

		yver := lemma
		if kort := reinsHTML(w.Short); kort != "" {
			yver += "  " + dim(kort)
		}
		b := Bolk{Yverskrift: yver}
		for _, t := range tydingar {
			b.Linor = append(b.Linor, fmt.Sprintf("%s. %s", t.Nr, avkort(t.Tekst, 240)))
			for j, d := range t.Doeme {
				if j >= 2 {
					break
				}
				b.Linor = append(b.Linor, "   "+dim("· ")+avkort(d, 170))
			}
		}
		if len(w.InflectedForm) > 0 {
			b.Linor = append(b.Linor, dim("former:  ")+strings.Join(w.InflectedForm, ", "))
		}
		svar.Bolkar = append(svar.Bolkar, b)
		svar.Grunnformer = append(svar.Grunnformer, lemma)

		u := nyttUppslag("føroysk", "Føroysk orðabók", lemma, klassa, rangFoeroysk)
		// Sprotin nummererer ikkje homografarne, men gjev deim kvar sin
		// artikkel i rekkjefylgd. «bók» træet er den andre — utan
		// nummeret smelta han og boki saman til ei kolonna.
		if i > 0 {
			u.Homograf = i + 1
		}
		u.Lenkja = sprotinLenkje + url.QueryEscape(lemma)
		if klassa == klasseNamnord && len(w.InflectedForm) == len(sprotinFall) {
			for k, f := range w.InflectedForm {
				// Sprotin skriv «-» der ei form ikkje finst. Det er
				// eit tomrom, ikkje ei form.
				if strings.TrimSpace(f) == "-" {
					continue
				}
				u.legg(sprotinFall[k], f)
			}
		} else {
			u.legg(sprotinGrunnslot(klassa), lemma)
		}
		for _, t := range tydingar {
			t.Kjelde = "Føroysk orðabók"
			u.Tydingar = append(u.Tydingar, t)
		}
		if !u.tomt() {
			svar.Uppslag = append(svar.Uppslag, *u)
		}
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

func sprotinGrunnslot(k ordklassa) slot {
	switch k {
	case klasseGjerningord:
		return infinitiv
	case klasseKjenneord:
		return positiv
	default:
		return eintUb
	}
}

// sprotinKlassa gjettar ordklassa. Sprotin skriv henne ikkje ut i eit
// eige felt, men bøygningi røper henne: seksten former er eit namnord
// med fire fall, og den korte bøygningsformi skriv verbet med «-ar -aði».
func sprotinKlassa(klasse, kort string, former int) ordklassa {
	k := strings.ToLower(reinsHTML(klasse) + " " + reinsHTML(kort))
	switch {
	case strings.Contains(k, "sagnorð"), strings.Contains(k, "vb"):
		return klasseGjerningord
	case strings.Contains(k, "lýsingarorð"), strings.Contains(k, "adj"):
		return klasseKjenneord
	case strings.Contains(k, "atburðarorð"), strings.Contains(k, "adv"):
		return klasseBiord
	case former == len(sprotinFall):
		return klasseNamnord
	}
	return klasseNamnord
}

// Tydingarne ligg i Explanation som HTML med Sprotins eigne klassor:
//
//	_r   nummeret paa tydingi
//	_h   sjølve forklaringi
//	_d   eit bruksdøme
//	_m   umskrivingi av eit fast uttrykk
//
// Bandet millom tyding og døme stend i strukturen — dømi ligg *inni*
// tydingseska — og skal ikkje klippast.
// Nøstingi er ekte: ei _h-eska held _p-eskor inni seg, og ei _r-eska
// held _eind- og _D-eskor. Difor naobInnhald, som tel taggarne, og ikkje
// eit ikkje-grisk regexp som stoggar paa fyrste </span>.
func sprotinTydingar(h string) []Tyding {
	if strings.TrimSpace(h) == "" {
		return nil
	}
	var ut []Tyding
	for _, eind := range naobInnhald(h, "_r") {
		var t Tyding
		flat := strings.TrimSpace(reinsHTML(eind))
		if n := sprotinNr.FindStringSubmatch(flat); n != nil {
			t.Nr = n[1]
		}
		// _h er forklaringi. Fyrste eska er tydingi; dei under henne er
		// presiseringar til faste uttrykk og høyra til dømi.
		for i, x := range naobInnhald(eind, "_h") {
			if tekst := strings.TrimSpace(reinsHTML(x)); tekst != "" && i == 0 {
				t.Tekst = tekst
			}
		}
		// _d er bruksdømi, _m umskrivingi av eit fast uttrykk.
		for _, x := range naobInnhald(eind, "_d") {
			t.leggDoeme(strings.TrimSpace(reinsHTML(x)))
		}
		if t.Tekst == "" && flat != "" {
			t.Tekst = avkort(strings.TrimSpace(strings.TrimPrefix(flat, t.Nr)), 300)
		}
		if t.Nr == "" {
			t.Nr = fmt.Sprint(len(ut) + 1)
		}
		if !t.tom() {
			ut = append(ut, t)
		}
	}
	if len(ut) == 0 {
		if tekst := strings.TrimSpace(reinsHTML(h)); tekst != "" {
			ut = append(ut, Tyding{Nr: "1", Tekst: avkort(tekst, 300)})
		}
	}
	return ut
}

var sprotinNr = regexp.MustCompile(`(?s)^\s*([0-9]+)`)
