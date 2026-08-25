package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ordbankKjelde er der oslo-bergen-tagger legg fullformlista si.
const ordbankKjelde = "~/.local/share/oslo-bergen-tagger/mtag/data/fullform_nn.txt.xz"

// ordbankBuffer er namnet paa den upppakka, UTF-8-umsette utgaava me
// leggja i buffermappa. Fila er kring 73 MB; ho vert skrivi ein gong og
// lesi rett fram sidan.
const ordbankBuffer = "fullform_nn.txt"

// ordbankMaksLinor set eit tak paa kor mange bøygningslinor eitt uppslag
// skal skriva ut. Sume paradigme er store, og skjermen er liten.
const ordbankMaksLinor = 48

// rad er ei lina or fullformlista.
type rad struct {
	lemmaID string
	lemma   string
	form    string
	tagg    string
	formNr  int
}

// sokOrdbank slær ordet upp i Norsk ordbank og skriv ut heile paradigmet
// til dei lemmai som anten heita som ordet eller hava det som ei form.
//
// Merk: ordbanken kodar statsnynorsk. Han er formsamling og kandidatrom —
// Aasen er domar. Difor stend han under Aasen i utskrifti.
func sokOrdbank(ctx context.Context, ord string) (Svar, error) {
	stig, err := ordbankKlar(ctx)
	if err != nil {
		return Svar{}, err
	}

	// Fyrste gjenomgangen: finn kva lemma-id-ar ordet i det heile rører ved.
	idar := map[string]bool{}
	err = ordbankLes(ctx, stig, func(r rad) {
		if jamnt(r.lemma, ord) || jamnt(r.form, ord) {
			idar[r.lemmaID] = true
		}
	})
	if err != nil {
		return Svar{}, err
	}
	if len(idar) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}

	// Andre gjenomgangen: hent heile paradigmet til kvar av deim.
	samla := map[string][]rad{}
	err = ordbankLes(ctx, stig, func(r rad) {
		if idar[r.lemmaID] {
			samla[r.lemmaID] = append(samla[r.lemmaID], r)
		}
	})
	if err != nil {
		return Svar{}, err
	}

	var idListe []string
	for id := range samla {
		idListe = append(idListe, id)
	}
	sort.Slice(idListe, func(i, j int) bool {
		a, _ := strconv.Atoi(idListe[i])
		b, _ := strconv.Atoi(idListe[j])
		if a != b {
			return a < b
		}
		return idListe[i] < idListe[j]
	})

	var svar Svar
	for nr, id := range idListe {
		svar.Bolkar = append(svar.Bolkar, ordbankBolk(id, samla[id]))
		// Grunnformi er det ordbanken kann laana dei hine kjeldorne: er
		// «boki» slegi upp, er det «bok» Aasen lyt spyrjast um.
		svar.Grunnformer = append(svar.Grunnformer, samla[id][0].lemma)
		for _, p := range ordbankUppslag(samla[id]) {
			if len(idListe) > 1 {
				p.Homograf = nr + 1
			}
			svar.Uppslag = append(svar.Uppslag, *p)
		}
	}
	return svar, nil
}

// ordbankLes gjeng gjenom den upppakka lista og kallar `paa` for kvar rad.
func ordbankLes(ctx context.Context, stig string, paa func(rad)) error {
	fil, err := os.Open(stig)
	if err != nil {
		return err
	}
	defer fil.Close()

	les := bufio.NewScanner(bufio.NewReaderSize(fil, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	teljar := 0
	for les.Scan() {
		// Sjaa etter avbrot no og daa, ikkje for kvar av ein million linor.
		if teljar++; teljar%50000 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		felt := strings.Split(les.Text(), "\t")
		if len(felt) < 6 {
			continue // hovudet i fila, og tome linor
		}
		nr, _ := strconv.Atoi(strings.TrimSpace(felt[5]))
		paa(rad{
			lemmaID: strings.TrimSpace(felt[0]),
			lemma:   felt[1],
			form:    felt[2],
			tagg:    felt[3],
			formNr:  nr,
		})
	}
	return les.Err()
}

// ordbankBolk skriv eitt paradigme ut. Trekk som alle formerne deler
// (t.d. «subst nøyt appell») vert løfta upp i yverskrifti, so linorne under
// berre visa det som skil deim.
func ordbankBolk(id string, radar []rad) Bolk {
	type nykel struct{ form, trekk string }
	normer := map[nykel]map[string]bool{}
	nr := map[nykel]int{}
	var orden []nykel
	var alleTrekk [][]string

	for _, r := range radar {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		norm := ""
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			norm, bitar = bitar[n-1], bitar[:n-1]
		}
		k := nykel{r.form, strings.Join(bitar, " ")}
		if normer[k] == nil {
			normer[k] = map[string]bool{}
			nr[k] = r.formNr
			orden = append(orden, k)
			alleTrekk = append(alleTrekk, bitar)
		}
		if norm != "" {
			normer[k][norm] = true
		}
	}

	felles := sams(alleTrekk)
	yver := radar[0].lemma
	if len(felles) > 0 {
		yver += "  " + dim(strings.Join(felles, " "))
	}
	yver += "  " + dim("#"+id)

	sort.SliceStable(orden, func(i, j int) bool {
		if nr[orden[i]] != nr[orden[j]] {
			return nr[orden[i]] < nr[orden[j]]
		}
		return orden[i].form < orden[j].form
	})

	b := Bolk{Yverskrift: yver}
	for i, k := range orden {
		if i >= ordbankMaksLinor {
			b.Linor = append(b.Linor, dim("… og "+talPaa(len(orden)-i, "form", "former")+" til"))
			break
		}
		att := strings.Fields(k.trekk)
		if len(att) >= len(felles) {
			att = att[len(felles):]
		}
		lina := fmt.Sprintf("%-22s %s", k.form, dim(strings.Join(att, " ")))
		if normer[k]["unormert"] && !normer[k]["normert"] {
			lina += "  " + dim("‹utanum 2012-normi›")
		}
		b.Linor = append(b.Linor, strings.TrimRight(lina, " "))
	}
	return b
}

// reinsTrekk kastar ut setningsmynstri ordbanken heng paa verbi —
// `<intrans1>`, `<trans11/av>`, `<part1/inn>` og liknande. Dei segja kva
// slags utfylling verbet tek, ikkje kva form ordet stend i, og eit einaste
// verb kann draga med seg tjuge av deim. Trekk som `<perf-part>`, som
// verkeleg segjer noko um formi, vert verande: dei hava korkje tal eller
// skraastrek i seg.
func reinsTrekk(bitar []string) []string {
	ut := bitar[:0:0]
	for _, b := range bitar {
		if strings.HasPrefix(b, "<") && strings.ContainsAny(b, "0123456789/") {
			continue
		}
		ut = append(ut, b)
	}
	return ut
}

// sams gjev det lengste sams byrjingsstykket av alle trekklistorne.
func sams(alle [][]string) []string {
	if len(alle) == 0 {
		return nil
	}
	felles := alle[0]
	for _, v := range alle[1:] {
		i := 0
		for i < len(felles) && i < len(v) && felles[i] == v[i] {
			i++
		}
		felles = felles[:i]
	}
	return felles
}

// ordbankKlar syter for at den upppakka lista finst i buffermappa, og gjev
// stigen til henne attende. Pakkar ho ut fyrste gongen — det tek eit par
// sekund; sidan er uppslagi snøgge.
func ordbankKlar(ctx context.Context) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	ut := filepath.Join(mappa, ordbankBuffer)

	kjelde := heimStig(os.Getenv("SLAAUPP_ORDBANK"))
	sett := kjelde != ""
	if !sett {
		kjelde = heimStig(ordbankKjelde)
	}
	kInfo, kFeil := os.Stat(kjelde)

	// Hev brukaren peikt ut ei fil sjølv, skal han faa vita at ho ikkje
	// finst — ikkje eit gamalt bufferssvar or ei onnor fil.
	if sett && kFeil != nil {
		return "", fmt.Errorf("SLAAUPP_ORDBANK peikar paa %s, som ikkje finst", kjelde)
	}

	// Bruk bufferen um han finst og ikkje er eldre enn kjelda.
	if uInfo, err := os.Stat(ut); err == nil && uInfo.Size() > 0 {
		if kFeil != nil || !kInfo.ModTime().After(uInfo.ModTime()) {
			return ut, nil
		}
	}
	if kFeil != nil {
		return "", feilVantar("fullformlista", ordbankKjelde,
			"klon oslo-bergen-tagger, eller set SLAAUPP_ORDBANK")
	}

	if err := pakkUt(ctx, kjelde, ut); err != nil {
		return "", err
	}
	return ut, nil
}

// pakkUt køyrer `xz -dc` yver kjelda og skriv resultatet um frå ISO-8859-1
// til UTF-8. Umsetjingi er beinveges: kvart byte er sitt eige kodepunkt.
func pakkUt(ctx context.Context, kjelde, ut string) error {
	if _, err := exec.LookPath("xz"); err != nil {
		return fmt.Errorf("treng «xz» for aa pakka ut ordbanken: %w", err)
	}
	cmd := exec.CommandContext(ctx, "xz", "-dc", kjelde)
	roer, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}

	mellombels := ut + ".nybygd"
	fil, err := os.Create(mellombels)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}

	skriv := bufio.NewWriterSize(fil, 1<<20)
	les := bufio.NewReaderSize(roer, 1<<20)
	feil := latin1TilUTF8(les, skriv)
	if feil == nil {
		feil = skriv.Flush()
	}
	lukk := fil.Close()
	vent := cmd.Wait()

	if feil == nil {
		feil = lukk
	}
	if feil == nil {
		feil = vent
	}
	if feil != nil {
		os.Remove(mellombels)
		return fmt.Errorf("pakka ut ordbanken: %w", feil)
	}
	return os.Rename(mellombels, ut)
}

func latin1TilUTF8(inn *bufio.Reader, ut *bufio.Writer) error {
	bunke := make([]byte, 64*1024)
	for {
		n, err := inn.Read(bunke)
		for _, b := range bunke[:n] {
			if b < 0x80 {
				if e := ut.WriteByte(b); e != nil {
					return e
				}
				continue
			}
			if _, e := ut.WriteRune(rune(b)); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// ---- samanlikningsformer ----

// ordbankKlassa les ordklassa or det fyrste ordmerket.
func ordbankKlassa(tagg string) ordklassa {
	bitar := strings.Fields(tagg)
	if len(bitar) == 0 {
		return klasseUkjend
	}
	switch bitar[0] {
	case "subst":
		return klasseNamnord
	case "verb":
		return klasseGjerningord
	case "adj":
		return klasseKjenneord
	case "adv":
		return klasseBiord
	default:
		return klasseUkjend
	}
}

// ordbankSlot omset ordbanken sine merke til ein slot. Merki er ei mengd,
// ikkje ei rekkja, so me sjaa etter kva som er til stades.
func ordbankSlot(klassa ordklassa, tagg string) slot {
	har := map[string]bool{}
	for _, b := range strings.Fields(tagg) {
		har[b] = true
	}
	switch klassa {
	case klasseNamnord:
		switch {
		case har["eint"] && har["ub"]:
			return eintUb
		case har["eint"] && har["bu"]:
			return eintBu
		case har["fl"] && har["ub"]:
			return fleirUb
		case har["fl"] && har["bu"]:
			return fleirBu
		}
	case klasseGjerningord:
		// Passiv og partisipp-adjektiv høyra ikkje heime i grunntabellen.
		if har["pass"] || har["adj"] {
			return slotUkjend
		}
		switch {
		case har["inf"]:
			return infinitiv
		case har["pres"]:
			return presens
		case har["pret"]:
			return preteritum
		case har["perf-part"]:
			return perfPart
		case har["imp"]:
			return imperativ
		}
	case klasseKjenneord:
		switch {
		case har["komp"]:
			return komparativ
		case har["sup"]:
			return superlativ
		case har["pos"]:
			return positiv
		}
	}
	return slotUkjend
}

// ordbankParadigme byggjer samanlikningsparadigmet for eitt lemma.
//
// Ordbanken kodar tvo ting i same fila: det som stend i 2012-normi, og
// det som stend utanfyre henne. Dei tvo er ikkje same maalet.
// «boki», «bøkerne», «husi» er ikkje sidebruk av statsnynorsk — dei er
// høgnorske former, og naar dei stod i den nynorske spalta, saag det ut
// som um Nynorskordboka førde deim. Ho gjer ikkje det.
//
// Difor tvo uppslag: dei normerte formerne til nynorsk, og dei som berre
// finst utanfyre normi til landsmaalet, der dei høyra heime. Ei
// sideform i den nynorske spalta skal koma fraa ordbøkene sjølve.
func ordbankUppslag(radar []rad) []*Uppslag {
	if len(radar) == 0 {
		return nil
	}
	klassa := ordbankKlassa(radar[0].tagg)
	if klassa == klasseUkjend {
		return nil
	}
	// Ei form er utanfyre normi berre naar ho er merkt «unormert» *og*
	// ikkje hev ein «normert» tvilling med same trekki. Ei rad aaleine
	// veit ikkje det; det lyt reknast yver heile paradigmet.
	type nykel struct{ form, trekk string }
	normer := map[nykel]map[string]bool{}
	for _, r := range radar {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		norm := ""
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			norm, bitar = bitar[n-1], bitar[:n-1]
		}
		k := nykel{r.form, strings.Join(bitar, " ")}
		if normer[k] == nil {
			normer[k] = map[string]bool{}
		}
		if norm != "" {
			normer[k][norm] = true
		}
	}
	utanfyre := func(r rad) bool {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			bitar = bitar[:n-1]
		}
		m := normer[nykel{r.form, strings.Join(bitar, " ")}]
		return m["unormert"] && !m["normert"]
	}

	inne := nyttUppslag("nynorsk", "Norsk ordbank", radar[0].lemma, klassa, rangNynorsk)
	utanfor := nyttUppslag("Aasen", "Norsk ordbank", radar[0].lemma, klassa, rangAasen)
	for _, r := range radar {
		if utanfyre(r) {
			utanfor.legg(ordbankSlot(klassa, r.tagg), r.form)
			continue
		}
		inne.legg(ordbankSlot(klassa, r.tagg), r.form)
	}
	var ut []*Uppslag
	if len(inne.Former) > 0 {
		ut = append(ut, inne)
	}
	if len(utanfor.Former) > 0 {
		ut = append(ut, utanfor)
	}
	return ut
}
