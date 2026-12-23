package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var danskKlient = nettklient()

// Dei danske listorne kjem frå Det Danske Sprog- og Litteraturselskab, som
// gjev deim ut under «DSL Åben Licens». Sjølve artikkelteksti i Den Danske
// Ordbog ligg bak ei botsperra paa ordnet.dk og er ikkje med her — det me
// hava er uppslagsordi, alle bøygde former, ordklassa og artikkel-nummeret,
// og med det siste kann ein ganga beint til artikkelen i nettlesaren.
const (
	ddoURL = "https://korpus.dsl.dk/download/ddo-fullform.zip"
	odsURL = "https://korpus.dsl.dk/download/ods-lemma.zip"

	ddoBuffer = "ddo-fullform.csv"
	odsBuffer = "ods-lemma.csv"

	// Lenkjor til artiklarne, til å klikka på.
	ddoLenkje = "https://ordnet.dk/ddo/ordbog?entry_id="
	odsLenkje = "https://ordnet.dk/ods/opslag?id="
)

// tellHomografar segjer kor mange artiklar DDO hev for eit lemma. Er det
// meir enn ein, kann ei tyding utan homografnummer ikkje festast.
func tellHomografar(ddo []danskArtikkel, lemma string) int {
	n := 0
	for _, a := range ddo {
		if jamnt(a.lemma, lemma) {
			n++
		}
	}
	return n
}

// danskMaksBolkar avgrensar kor mange artiklar me visa. Sume former høyra
// til mange lemma paa ein gong.
const danskMaksBolkar = 6

// danskArtikkel er ei rad or ei av dei tvo listorne.
type danskArtikkel struct {
	lemma     string
	homograf  string
	ordklasse string
	id        string
	former    []string // berre DDO; ODS-lista hev inkje bøygningi
}

// sokDansk slær ordet upp i Den Danske Ordbog og i Ordbog over det danske
// Sprog. ODS er den historiske — det er det maalet Aasen sjølv skreiv
// tydingarne sine paa, so han er ofte den beste jamføringi.
// ---- DDO-sidor lagra frå ein ekte lesar ----
//
// Etymologien hjaa Den Danske Ordbog stend berre paa ordnet.dk, og
// ordnet.dk ligg attum ei bot-sperra som svarar 202 med ei
// JS-utfordring til alt som ikkje er ein nettlesar. Dei opne datasetti
// frå DSL hev han ikkje: der er det fullformer, lemma og synonym, og
// ingen ting um upphavet.
//
// Men dette verktøyet er ein lesar. Sida kann lastast i den nettlesaren
// som alt er logga inn og alt hev løyst utfordringi, og lagrast her. Ligg
// ho i mappa, les me henne; ligg ho ikkje der, gjeng resten sin gang.
//
//	~/.cache/slaaupp/ddo/<ord>.html
const ddoSidemappe = "ddo"

var (
	ddoOpprinn = regexp.MustCompile(`(?is)Oprindelse(.{0,1000})`)
	ddoStopp   = []string{"Betydninger", "Betydning og brug", "Faste udtryk",
		"Ordforbindelser", "Se også", "Synonymer", "Bøjning", "Udtale"}
)

// ddoUpphav les «Oprindelse» or ei lagra ordnet.dk-sida.
func ddoUpphav(ord string) string {
	stig, err := bufferFil(ddoSidemappe, ord)
	if err != nil {
		return ""
	}
	raatt, err := osLes(stig)
	if err != nil || len(raatt) == 0 {
		return ""
	}
	m := ddoOpprinn.FindStringSubmatch(string(raatt))
	if m == nil {
		return ""
	}
	tekst := reinsHTML(m[1])
	for _, stopp := range ddoStopp {
		if i := strings.Index(tekst, stopp); i > 0 {
			tekst = tekst[:i]
		}
	}
	tekst = strings.TrimSpace(strings.Trim(strings.TrimSpace(tekst), "·|—–-"))
	if len([]rune(tekst)) < 4 {
		return ""
	}
	return avkort(tekst, 240)
}

// ddoLenkje2 er adressa til søket, til aa opna i lesaren.
func ddoLenkje2(ord string) string {
	return "https://ordnet.dk/ddo/ordbog?query=" + url.QueryEscape(ord)
}

func sokDansk(ctx context.Context, ord string) (Svar, error) {
	ddoStig, err := danskKlar(ctx, ddoURL, ddoBuffer)
	if err != nil {
		return Svar{}, err
	}
	odsStig, err := danskKlar(ctx, odsURL, odsBuffer)
	if err != nil {
		return Svar{}, err
	}

	ddo, err := ddoSok(ddoStig, ord)
	if err != nil {
		return Svar{}, err
	}
	ods, err := odsSok(odsStig, ord)
	if err != nil {
		return Svar{}, err
	}

	// Tydingarne kjem or DanNet. Dei er dei same definisjonarne som stend i
	// Den Danske Ordbog, med bruksdømi attaat — difor stend dei rett under
	// DDO-uppslagi og ikkje for seg sjølve.
	tydingar, dannetFeil := sokDanNet(ctx, ord)

	var svar Svar
	for i, a := range ddo {
		if i >= danskMaksBolkar {
			svar.Bolkar = append(svar.Bolkar, Bolk{
				Yverskrift: dim("… og " + talPaa(len(ddo)-i, "artikkel", "artiklar") + " til i DDO"),
			})
			break
		}
		svar.Bolkar = append(svar.Bolkar, danskBolk("Den Danske Ordbog", a, ddoLenkje))
		svar.Grunnformer = append(svar.Grunnformer, a.lemma)
	}
	for i, t := range tydingar {
		if i >= dannetMaksBolkar {
			svar.Bolkar = append(svar.Bolkar, Bolk{
				Yverskrift: dim("… og " + talPaa(len(tydingar)-i, "tyding", "tydingar") + " til i DanNet"),
			})
			break
		}
		svar.Bolkar = append(svar.Bolkar, dannetBolk(i+1, t))
	}
	if dannetFeil != nil {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("DanNet svara ikkje"),
			Linor:      []string{dannetFeil.Error()},
		})
	}
	for i, a := range ods {
		if i >= danskMaksBolkar {
			break
		}
		svar.Bolkar = append(svar.Bolkar, danskBolk("Ordbog over det danske Sprog", a, odsLenkje))
		svar.Grunnformer = append(svar.Grunnformer, a.lemma)
	}

	// Til tabellen treng me bøygningsmerke, og dei hev DDO-fullformlista
	// ikkje. Flexikon hev deim — me slaa upp der paa dei lemmai DDO alt
	// hev løyst for oss.
	var lemma []string
	for _, a := range ddo {
		lemma = append(lemma, a.lemma)
	}
	if len(lemma) == 0 {
		lemma = append(lemma, ord)
	}
	if para, err := flexikonUppslag(ctx, lemma); err == nil {
		// Legg tydingarne frå DanNet og artikkellenkja frå DDO inn i den
		// same danske kolonna som formerne.
		// DanNet kjenner ingen homograf. Difor kann me ikkje vita um
		// «lille, trekantet frugt» høyrer til bog1 eller bog2, og daa
		// skal me korkje gjeta eller skriva henne under baade. Ho gjeng
		// paa den fyrste artikkelen i ordklassa, merkt uankra, og
		// sida segjer frå.
		brukt := map[ordklassa]bool{}
		for i := range para {
			for _, t := range tydingar {
				// DanNet-tydingi lyt høyra til same ordklassa som formerne.
				// Elles fær verbet «boge» namnordstydingi «del af Bibelen».
				if t.klassa != para[i].Klassa || brukt[t.klassa] {
					continue
				}
				ny := para[i].leggTydingMed(t.gloss, t.døme...)
				if ny != nil {
					ny.Kjelde = "DanNet"
					ny.Uankra = tellHomografar(ddo, para[i].Lemma) > 1
				}
			}
			brukt[para[i].Klassa] = true
			for _, a := range ddo {
				if jamnt(a.lemma, para[i].Lemma) && a.id != "" {
					para[i].Lenkja = ddoLenkje + a.id
					break
				}
			}
		}
		svar.Uppslag = append(svar.Uppslag, para...)
	} else {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("flexikon svara ikkje"),
			Linor:      []string{err.Error()},
		})
	}

	// Upphavet hjaa DDO stend berre paa ordnet.dk, og ordnet.dk svarar
	// 401 til alt som ikkje er ein nettlesar. Me les difor sidor som er
	// lagra fraa ein ekte lesar — men er mappa tom, tagde verktøyet
	// heilt um det, og daa saag det ut som um dansk ikkje *hadde* noko
	// upphav. Eit tomrom skal segja frå at det er eit tomrom.
	if len(svar.Bolkar) > 0 && ddoUpphav(ord) == "" {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("upphav: ikkje lagra"),
			Linor: []string{
				"ordnet.dk svarar 401 til alt som ikkje er ein nettlesar, so",
				"«Oprindelse» lyt lagrast fraa lesaren:",
				"  " + ddoLenkje2(ord),
				"  lagra sida som ~/.cache/slaaupp/" + ddoSidemappe + "/" + ord + ".html",
			},
		})
	}

	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

func danskBolk(bok string, a danskArtikkel, lenkje string) Bolk {
	yver := bok + "  " + a.lemma
	if a.homograf != "" {
		yver += homografMerkeStreng(a.homograf)
	}
	if a.ordklasse != "" {
		yver += "  " + dim(a.ordklasse)
	}
	b := Bolk{Yverskrift: yver}
	if len(a.former) > 0 {
		b.Linor = append(b.Linor, dim("former:  ")+listaAv(a.former))
	}
	if a.id != "" {
		b.Linor = append(b.Linor, dim("artikkel: ")+lenkje+a.id)
	}
	return b
}

func homografMerkeStreng(s string) string {
	hev := []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")
	var ut []rune
	for _, r := range s {
		if r < '0' || r > '9' {
			return " (" + s + ")"
		}
		ut = append(ut, hev[r-'0'])
	}
	return string(ut)
}

// ddoSok leitar i fullformlista. Ei rad er
//
//	fullform \t lemma \t homograf \t ordklasse \t artikkel-id
//
// Treffer ordet ei bøygd form, samlar me heile paradigmet til den artikkelen.
func ddoSok(stig, ord string) ([]danskArtikkel, error) {
	// Fyrste gjenomgangen: kva artiklar rører ordet ved?
	ynskte := map[string]bool{}
	err := lesRadar(stig, 5, func(f []string) {
		if jamnt(f[0], ord) || jamnt(f[1], ord) {
			ynskte[f[4]] = true
		}
	})
	if err != nil {
		return nil, err
	}
	if len(ynskte) == 0 {
		return nil, nil
	}

	// Andre: hent alle formerne deira.
	etter := map[string]*danskArtikkel{}
	var orden []string
	sett := map[string]bool{}
	err = lesRadar(stig, 5, func(f []string) {
		if !ynskte[f[4]] {
			return
		}
		a := etter[f[4]]
		if a == nil {
			a = &danskArtikkel{lemma: f[1], homograf: f[2], ordklasse: f[3], id: f[4]}
			etter[f[4]] = a
			orden = append(orden, f[4])
		}
		if n := f[4] + "\x00" + f[0]; !sett[n] {
			sett[n] = true
			a.former = append(a.former, f[0])
		}
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(orden)
	var ut []danskArtikkel
	for _, id := range orden {
		ut = append(ut, *etter[id])
	}
	return ut, nil
}

// odsSok leitar i lemmalista. Ei rad er
//
//	lemma \t homograf \t ordklasse \t id
func odsSok(stig, ord string) ([]danskArtikkel, error) {
	var ut []danskArtikkel
	err := lesRadar(stig, 4, func(f []string) {
		if jamnt(f[0], ord) {
			ut = append(ut, danskArtikkel{lemma: f[0], homograf: f[1], ordklasse: f[2], id: f[3]})
		}
	})
	return ut, err
}

// lesRadar gjeng gjenom ei tab-skild fil og kallar `paa` for kvar rad som
// hev minst so mange felt som venta.
func lesRadar(stig string, minst int, paa func([]string)) error {
	fil, err := os.Open(stig)
	if err != nil {
		return err
	}
	defer fil.Close()

	les := bufio.NewScanner(bufio.NewReaderSize(fil, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		f := strings.Split(les.Text(), "\t")
		if len(f) < minst {
			continue
		}
		paa(f)
	}
	return les.Err()
}

// danskKlar hentar og pakkar ut ei av listorne fyrste gongen ho trengst,
// og gjev stigen til henne i buffermappa attende sidan.
func danskKlar(ctx context.Context, adresse, namn string) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	stig := filepath.Join(mappa, namn)
	if fi, err := os.Stat(stig); err == nil && fi.Size() > 0 {
		return stig, nil
	}

	// Listorne er lokale so snart dei ein gong er henta — som ordbanken.
	// Men fyrste gongen lyt me ut paa nettet, og daa skal brukaren faa vita
	// kvifor um han hev bede um -utan-nett.

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := danskKlient.Do(req)
	if err != nil {
		return "", fmt.Errorf("henta %s: %w", namn, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("korpus.dsl.dk svara %s paa %s", resp.Status, namn)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	pakke, err := zip.NewReader(bytes.NewReader(raatt), int64(len(raatt)))
	if err != nil {
		return "", fmt.Errorf("opna %s: %w", namn, err)
	}

	// Pakkorne hava éi csv-fil kvar.
	var inni *zip.File
	for _, f := range pakke.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			inni = f
			break
		}
	}
	if inni == nil {
		return "", fmt.Errorf("fann ingi csv-fil i %s", namn)
	}

	kjelde, err := inni.Open()
	if err != nil {
		return "", err
	}
	defer kjelde.Close()

	mellombels := stig + ".nybygd"
	ut, err := os.Create(mellombels)
	if err != nil {
		return "", err
	}
	_, kopiFeil := io.Copy(ut, kjelde)
	lukk := ut.Close()
	if kopiFeil == nil {
		kopiFeil = lukk
	}
	if kopiFeil != nil {
		os.Remove(mellombels)
		return "", kopiFeil
	}
	return stig, os.Rename(mellombels, stig)
}

// dannetBolk skriv ei DanNet-tyding: forklaringi, dei jamgode ordi og
// bruksdømi.
func dannetBolk(nr int, t dannetTyding) Bolk {
	yver := fmt.Sprintf("DanNet  tyding %d", nr)
	if t.ordklasse != "" {
		yver += "  " + dim(t.ordklasse)
	}
	b := Bolk{Yverskrift: yver}
	if t.gloss != "" {
		b.Linor = append(b.Linor, avkort(t.gloss, 320))
	}
	if len(t.synonym) > 0 {
		b.Linor = append(b.Linor, dim("jamgodt: ")+listaAv(t.synonym))
	}
	for i, d := range t.døme {
		if i >= dannetMaksDøme {
			break
		}
		b.Linor = append(b.Linor, "  "+dim("· ")+avkort(d, 180))
	}
	return b
}
