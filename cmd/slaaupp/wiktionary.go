package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// wiktionaryEndepunkt er REST-endepunktet som gjev ferdig utgreidde
// tydingar for eit uppslagsord — mykje reinare enn å tolka wikitekst.
const wiktionaryEndepunkt = "https://en.wiktionary.org/api/rest_v1/page/definition/"

// wiktionaryMaal er dei maali me bry oss um. Wiktionary hev tri dusin
// sprak paa eit ord som «bok», og alt frå tyrkisk til marshallesisk er
// berre støy her. Desse er dei som segja noko um eit norskt ord:
// grannemaali, dei gamle stigi, og laangjevarane Aasen sjølv jamfører med.
var wiktionaryMaal = []string{
	"Norwegian Nynorsk",
	"Norwegian Bokmål",
	"Norwegian",
	"Old Norse",
	"Icelandic",
	"Faroese",
	"Swedish",
	"Old Swedish",
	"Danish",
	"Old Danish",
	"Middle Low German",
	"Proto-Germanic",
}

// wiktionaryMaksTydingar er kor mange tydingar kvart maal fær visa.
const wiktionaryMaksTydingar = 4

// wiktionaryMaksDøme er kor mange bruksdøme kvar tyding fær visa.
const wiktionaryMaksDøme = 2

type wiktionaryArtikkel struct {
	PartOfSpeech string `json:"partOfSpeech"`
	Language     string `json:"language"`
	Definitions  []struct {
		Definition     string `json:"definition"`
		ParsedExamples []struct {
			Example     string `json:"example"`
			Translation string `json:"translation"`
		} `json:"parsedExamples"`
	} `json:"definitions"`
}

// sokWiktionary hentar tydingarne for ordet og siktar deim ned til dei
// maali som er verde noko for landsmaalet.
func sokWiktionary(ctx context.Context, ord string) (Svar, error) {
	raatt, err := wiktionaryTydingar(ctx, ord)
	if err != nil {
		return Svar{}, err
	}
	if len(raatt) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}
	// Svaret er ein tabell nykla paa wiki-koden; alle artiklarne ligg samla
	// under «en», men me bry oss ikkje um nykelen, berre um innhaldet.
	var etter map[string][]wiktionaryArtikkel
	if err := json.Unmarshal(raatt, &etter); err != nil {
		return Svar{}, fmt.Errorf("tolka svaret: %w", err)
	}

	vil := map[string]int{}
	for i, m := range wiktionaryMaal {
		vil[m] = i
	}

	// Samla artiklarne per maal, og hald maali i den rekkjefylgdi me sette
	// deim upp i — nynorsk fyrst, so dei gamle stigi, so grannarne.
	type gruppa struct {
		rang     int
		artiklar []wiktionaryArtikkel
	}
	grupper := map[string]*gruppa{}
	for _, artiklar := range etter {
		for _, a := range artiklar {
			rang, ok := vil[a.Language]
			if !ok {
				continue
			}
			g := grupper[a.Language]
			if g == nil {
				g = &gruppa{rang: rang}
				grupper[a.Language] = g
			}
			g.artiklar = append(g.artiklar, a)
		}
	}
	if len(grupper) == 0 {
		return Svar{Merknad: "inkje paa noko nordisk eller germansk maal"}, nil
	}

	// Etymologien ligg i wikiteksti, ikkje i REST-svaret, so han lyt
	// hentast for seg. Feilar det, gjeng resten sin gang.
	// Eitt kall gjev baade wikiteksti (etymologien) og den teikna sida
	// (bøygningstabellane), og svaret vert lagt i buffermappa.
	var upphav map[string]string
	var fleireUpphav map[string]bool
	var former map[string]map[slot][]string
	var formkjoen map[string]string
	sida, sidaFeil := wiktionaryParse(ctx, ord)
	if sidaFeil == nil {
		upphav, fleireUpphav = wiktionaryEtymologi(sida)
		former, formkjoen = wiktionaryFormer(sida)
	}
	// Etymologien gjeld eitt ord, ikkje ei sida. «Gås» er ein fugl paa
	// svensk og dansk, men ogso presens passiv av «gå» — og upphavet til
	// fuglen hev ingen ting med verbet aa gjera. Difor berre ein gong per
	// maal, paa den fyrste ordklassa etymologibolken stend yver.
	upphavLagt := map[string]bool{}

	var svar Svar
	for _, maal := range wiktionaryMaal {
		g := grupper[maal]
		if g == nil {
			continue
		}
		for _, a := range g.artiklar {
			if b, ok := wiktionaryBolk(maal, a); ok {
				svar.Bolkar = append(svar.Bolkar, b)
			}
			if u := wiktionaryUppslag(maal, ord, a); u != nil {
				if fm, ja := wiktionaryFormmaal[maal]; ja && u.Klassa == klasseNamnord {
					for s, v := range former[fm.maal] {
						for _, f := range v {
							u.legg(s, f)
						}
					}
					if u.Kjoen == "" {
						u.Kjoen = formkjoen[fm.maal]
					}
				}
				svar.Uppslag = append(svar.Uppslag, *u)
			}
			// Upphavet gjeng i kolonna til maalet sjølv — svensk etymologi
			// i den svenske kolonna, ikkje i ei eigi Wiktionary-kolonna.
			if m, vil := wiktionaryUpphavsmaal[maal]; vil && upphav[maal] != "" &&
				!upphavLagt[maal] && !fleireUpphav[maal] {
				if klassa := wiktionaryKlassa(a.PartOfSpeech); klassa != klasseUkjend {
					u := nyttUppslag(m.maal, "Wiktionary", ord, klassa, m.rang)
					u.leggUpphav(upphav[maal])
					svar.Uppslag = append(svar.Uppslag, *u)
					upphavLagt[maal] = true
				}
			}
		}
	}
	if len(upphav) > 0 {
		b := Bolk{Yverskrift: "upphav"}
		for _, maal := range wiktionaryMaal {
			if u := upphav[maal]; u != "" {
				b.Linor = append(b.Linor, dim(maal+": ")+u)
			}
		}
		if len(b.Linor) > 0 {
			svar.Bolkar = append(svar.Bolkar, b)
		}
	}
	if sidaFeil != nil {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("etymologi og bøygning svara ikkje"),
			Linor:      []string{sidaFeil.Error()},
		})
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "inkje paa noko nordisk eller germansk maal"
	}
	return svar, nil
}

func wiktionaryKlassa(s string) ordklassa {
	switch strings.ToLower(s) {
	case "noun":
		return klasseNamnord
	case "verb":
		return klasseGjerningord
	case "adjective":
		return klasseKjenneord
	default:
		return klasseUkjend
	}
}

// wiktionaryTydingar hentar tydingane frå REST-endepunktet, or
// buffermappa naar dei ligg der. Tom bolk tyder «ordet finst ikkje».
func wiktionaryTydingar(ctx context.Context, ord string) ([]byte, error) {
	stig, _ := bufferFil("wiktionary-tyding", ord)
	if stig != "" {
		if b, err := osLes(stig); err == nil {
			return b, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		wiktionaryEndepunkt+url.PathEscape(ord), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nettfeil: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		if stig != "" {
			osSkriv(stig, nil)
		}
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	return raatt, nil
}

func wiktionaryBolk(maal string, a wiktionaryArtikkel) (Bolk, bool) {
	yver := maal
	if a.PartOfSpeech != "" {
		yver += "  " + dim(strings.ToLower(a.PartOfSpeech))
	}
	b := Bolk{Yverskrift: yver}

	vist := 0
	for _, d := range a.Definitions {
		tekst := reinsHTML(d.Definition)
		if tekst == "" {
			continue
		}
		if vist >= wiktionaryMaksTydingar {
			b.Linor = append(b.Linor, dim("…"))
			break
		}
		vist++
		b.Linor = append(b.Linor, fmt.Sprintf("%d. %s", vist, avkort(tekst, 260)))

		for i, d2 := range d.ParsedExamples {
			if i >= wiktionaryMaksDøme {
				break
			}
			døme := reinsHTML(d2.Example)
			if døme == "" {
				continue
			}
			lina := "     " + dim("· ") + døme
			if t := reinsHTML(d2.Translation); t != "" {
				lina += dim("  — " + avkort(t, 100))
			}
			b.Linor = append(b.Linor, lina)
		}
	}
	return b, vist > 0
}

// wiktionaryMatrisemaal er dei maali som fortena ei eigi kolonna i
// matrisa. Norrønt er det viktigaste: det er rotmaalet, og Aasen bygde
// heile norma si paa det. Islandsk stend attmed av di det er det einaste
// nordiske maalet som hev halde bøygningi.
var wiktionaryMatrisemaal = map[string]struct {
	namn string
	rang int
}{
	"Old Norse": {"norrønt", rangNorroent},
	"Icelandic": {"islandsk", rangIslandsk},
}

func wiktionaryUppslag(maal, ord string, a wiktionaryArtikkel) *Uppslag {
	m, vil := wiktionaryMatrisemaal[maal]
	if !vil {
		return nil
	}
	klassa := wiktionaryKlassa(a.PartOfSpeech)
	if klassa == klasseUkjend {
		return nil
	}

	u := nyttUppslag(m.namn, "Wiktionary", ord, klassa, m.rang)
	for _, d := range a.Definitions {
		u.leggTyding(avkort(reinsHTML(d.Definition), 200))
		for _, e := range d.ParsedExamples {
			u.leggDoeme(reinsHTML(e.Example))
		}
	}
	if u.tomt() {
		return nil
	}
	return u
}

// ---- etymologi ----

// Etymologien ligg ikkje i REST-endepunktet, berre i sjølve wikiteksti.
// Difor eit kall til, mot det gamle MediaWiki-APIet.
const wiktionaryTekstAPI = "https://en.wiktionary.org/w/api.php"

// wiktionaryUpphavsmaal segjer kva kolonna etymologien til kvart maal skal
// leggjast i. Svensk og dansk stend her av di korkje Svenska Akademien
// eller DSL gjeva oss upphav i det heile — Wiktionary er den einaste frie
// kjelda som gjer det for dei tvo.
var wiktionaryUpphavsmaal = map[string]struct {
	maal string
	rang int
}{
	"Swedish":           {"svensk", rangSvensk},
	"Danish":            {"dansk", rangDansk},
	"Norwegian Nynorsk": {"nynorsk", rangNynorsk},
	"Norwegian Bokmål":  {"bokmål", rangBokmaal},
	"Old Norse":         {"norrønt", rangNorroent},
	"Icelandic":         {"islandsk", rangIslandsk},
}

// Go-regexp hev ikkje lookahead, so bolkarne vert delte for hand: ei
// linja som byrjar og endar paa likskapsteikn er ei yverskrift, og talet
// paa teikn segjer kor djupt ho ligg.
var malRe2 = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// yverskrift gjev namnet og djupna til ei wiki-yverskrift, eller djupn 0
// um linja ikkje er ei yverskrift.
func yverskrift(lina string) (string, int) {
	s := strings.TrimSpace(lina)
	n := 0
	for n < len(s)/2 && s[n] == '=' && s[len(s)-1-n] == '=' {
		n++
	}
	if n < 2 {
		return "", 0
	}
	return strings.TrimSpace(s[n : len(s)-n]), n
}

// etymologiBolk finn Etymology-bolken inne i eit maalbolk.
func etymologiBolk(linor []string) string {
	var ut []string
	inni := false
	for _, l := range linor {
		namn, djupn := yverskrift(l)
		if djupn > 0 {
			if inni {
				break // neste yverskrift, uansett djupn — bolken er slutt
			}
			inni = djupn > 2 && strings.HasPrefix(namn, "Etymology")
			continue
		}
		if inni {
			ut = append(ut, l)
		}
	}
	return strings.Join(ut, " ")
}

// wiktionarySida er svaret frå parse-APIet: baade wikiteksti (til
// etymologien) og den teikna sida (til bøygningstabellane). Me spyr um
// baae i eitt kall — Wiktionary svarar 429 um ein hamrar laus, og
// uppslaget vaart rører sida tri gonger elles.
type wiktionarySida struct {
	Parse struct {
		Wikitext string `json:"wikitext"`
		Text     string `json:"text"`
	} `json:"parse"`
}

// wiktionaryParse hentar sida, or buffermappa naar ho ligg der.
func wiktionaryParse(ctx context.Context, ord string) (*wiktionarySida, error) {
	stig, _ := bufferFil("wiktionary", ord)
	if stig != "" {
		if b, err := osLes(stig); err == nil {
			var s wiktionarySida
			if len(b) == 0 {
				return &s, nil // hugsa: sida finst ikkje
			}
			if json.Unmarshal(b, &s) == nil {
				return &s, nil
			}
		}
	}

	adresse := wiktionaryTekstAPI + "?" + url.Values{
		"action":        {"parse"},
		"page":          {ord},
		"prop":          {"wikitext|text"},
		"format":        {"json"},
		"formatversion": {"2"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		if stig != "" {
			osSkriv(stig, nil)
		}
		return &wiktionarySida{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	var s wiktionarySida
	if err := json.Unmarshal(raatt, &s); err != nil {
		return nil, err
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	return &s, nil
}

// wiktionaryEtymologi plukkar ut etymologi-bolken for kvart maal me bry
// oss um.
func wiktionaryEtymologi(sida *wiktionarySida) (map[string]string, map[string]bool) {
	kropp := sida

	// Del teksti i maalbolkar paa yverskrifterne med tvo likskapsteikn.
	ut := map[string]string{}
	// fleire segjer at maalet hev meir enn ein etymologibolk. Daa er
	// ordet tvo ord paa den sida, og me kann ikkje vita kva bolk som
	// høyrer til kva ordklassa utan aa lesa heile avsnittstreet. Betre aa
	// segja ingen ting enn aa gjeva verbet upphavet til substantivet.
	fleire := map[string]bool{}
	var maal string
	var samla []string
	lukk := func() {
		if maal == "" {
			return
		}
		if _, vil := wiktionaryUpphavsmaal[maal]; vil {
			tal := 0
			for _, l := range samla {
				if namn, djupn := yverskrift(l); djupn >= 3 &&
					strings.HasPrefix(strings.ToLower(namn), "etymology") {
					tal++
				}
			}
			if tal > 1 {
				fleire[maal] = true
			}
			if s := tydWikiMal(etymologiBolk(samla)); s != "" {
				ut[maal] = s
			}
		}
		samla = nil
	}
	for _, lina := range strings.Split(kropp.Parse.Wikitext, "\n") {
		if namn, djupn := yverskrift(lina); djupn == 2 {
			lukk()
			maal = namn
			continue
		}
		if maal != "" {
			samla = append(samla, lina)
		}
	}
	lukk()
	return ut, fleire
}

// wikiMaalnamn er dei sprakkodane som dukka upp i nordisk etymologi.
var wikiMaalnamn = map[string]string{
	"non": "norrønt", "gmq-osw": "gamalsvensk", "gmq-oda": "gamaldansk",
	"gml": "lågtysk", "goh": "gamalhøgtysk", "osx": "gamalsaksisk",
	"ang": "gamalengelsk", "gem-pro": "urgermansk", "gmw-pro": "urvestgermansk",
	"ine-pro": "urindoeuropeisk", "la": "latin", "grc": "gresk", "fr": "fransk",
	"de": "tysk", "nl": "nederlandsk", "en": "engelsk", "is": "islandsk",
	"da": "dansk", "sv": "svensk", "no": "norskt", "nn": "nynorsk", "nb": "bokmål",
}

// malVerb segjer korleis kvar malen skal lesast.
var malVerb = map[string]string{
	"bor": "lånt frå", "inh": "arva frå", "der": "frå",
	"cog": "jamfør", "uder": "frå",
}

// tydWikiMal gjer wikimalar um til lesande tekst:
//
//	{{inh+|sv|gmq-osw|glas}}  ->  arva frå gamalsvensk «glas»
//
// Malar me ikkje kjenner, og reine kategorimalar som `dercat`, vert kasta.
// Er det inkje att, gjev funksjonen tom streng — betre inkje enn ei
// halvtolka malrest.
func tydWikiMal(s string) string {
	// Wikilenkjor kann standa inne i malfelti; hakeparentesane skal ikkje
	// fylgja med ut i teksti.
	s = strings.NewReplacer("[[", "", "]]", "").Replace(s)
	var bitar []string
	for _, m := range malRe2.FindAllStringSubmatch(s, -1) {
		felt := strings.Split(m[1], "|")
		namn := strings.TrimSuffix(strings.TrimSpace(felt[0]), "+")
		switch namn {
		case "m", "l", "mention":
			if len(felt) >= 3 {
				bitar = append(bitar, "«"+felt[2]+"»")
			}
			continue
		case "dercat", "root", "etydate", "senseid":
			continue
		}
		verb, kjend := malVerb[namn]
		if !kjend || len(felt) < 3 {
			continue
		}
		// felt: [mal, maalet sjølv, kjeldemaalet, ordet]
		kjelde := strings.TrimSpace(felt[2])
		if n, ja := wikiMaalnamn[kjelde]; ja {
			kjelde = n
		}
		if kjelde == "" {
			continue
		}
		lekk := verb + " " + kjelde
		if len(felt) >= 4 {
			if o := strings.TrimSpace(felt[3]); o != "" && !strings.Contains(o, "=") {
				lekk += " «" + o + "»"
			}
		}
		bitar = append(bitar, lekk)
	}
	return strings.Join(bitar, ", ")
}

// ---- bøygningstabellar ----

// Norrønt hev fire kasus, og det er nett dei ein vil sjaa naar ein lærer
// nordisk formlære. Wiktionary teiknar deim i ein tabell med klassa
// «inflection-table», og den tabellen fær me berre or den ferdig teikna
// sida — malen i wikiteksti er `{{non-decl-n-a|hús|…}}`, og aa rekna
// honom ut sjølv ville vera aa skriva Wiktionary sitt malverk paa nytt.
//
// Same tabellforma vert nytta for islandsk og færøysk, so den eine
// tolkaren tener alle tri.
var wiktionaryFormmaal = map[string]struct {
	maal string
	rang int
}{
	"Old Norse": {"norrønt", rangNorroent},
	"Icelandic": {"islandsk", rangIslandsk},
}

var (
	wikTabell = regexp.MustCompile(`(?is)<table[^>]*class="[^"]*\binflection-table\b[^"]*"[^>]*>(.*?)</table>`)
	wikRad    = regexp.MustCompile(`(?is)<tr[^>]*>(.*)?</tr>`)
	wikRadar  = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	// Merkelappen fyrst, so alle eigenskapane i eitt, so innhaldet.
	// Ein lat prefiks fyre colspan ville sluka honom, og daa vart tvo
	// kolonnor til éi og heile tabellen skeiv.
	wikCeller  = regexp.MustCompile(`(?is)<t([hd])([^>]*)>(.*?)</t[hd]>`)
	wikColspan = regexp.MustCompile(`(?i)colspan\s*=\s*"?(\d+)`)
	wikSeksjon = regexp.MustCompile(`(?is)<h2[^>]*\bid="([^"]+)"`)
)

// wiktionaryFormer hentar den teikna sida og les bøygningstabellane for
// dei maali me visa i matrisa.
func wiktionaryFormer(kropp *wiktionarySida) (map[string]map[slot][]string, map[string]string) {
	ut := map[string]map[slot][]string{}
	kjoen := map[string]string{}
	for maal, bolk := range wiktionarySeksjonar(kropp.Parse.Text) {
		m, vil := wiktionaryFormmaal[maal]
		if !vil {
			continue
		}
		for _, tab := range wikTabell.FindAllStringSubmatch(bolk, -1) {
			former, k := wiktionaryTabell(tab[1])
			if len(former) == 0 {
				continue
			}
			if k != "" && kjoen[m.maal] == "" {
				kjoen[m.maal] = k
			}
			if ut[m.maal] == nil {
				ut[m.maal] = map[slot][]string{}
			}
			for s, v := range former {
				ut[m.maal][s] = append(ut[m.maal][s], v...)
			}
		}
	}
	return ut, kjoen
}

// wiktionarySeksjonar deler den teikna sida paa maal-yverskrifterne.
// Id-en er maalnamnet med understrek: «Old_Norse».
func wiktionarySeksjonar(h string) map[string]string {
	plassar := wikSeksjon.FindAllStringSubmatchIndex(h, -1)
	ut := map[string]string{}
	for i, p := range plassar {
		namn := strings.ReplaceAll(h[p[2]:p[3]], "_", " ")
		slutt := len(h)
		if i+1 < len(plassar) {
			slutt = plassar[i+1][0]
		}
		ut[namn] = h[p[1]:slutt]
	}
	return ut
}

// wiktionaryTabell les ein bøygningstabell. Dei tvo fyrste radene segjer
// kva kolonnorne tyder — «singular/plural» yver «indefinite/definite» —
// og kvar rad under byrjar med kasusnamnet.
func wiktionaryTabell(tab string) (map[slot][]string, string) {
	type kol struct{ tal, art string }
	var kolonnor []kol
	ut := map[slot][]string{}
	kjoen := ""

	for _, r := range wikRadar.FindAllStringSubmatch(tab, -1) {
		var celler []string
		var spenn []int
		for _, c := range wikCeller.FindAllStringSubmatch(r[1], -1) {
			n := 1
			if m := wikColspan.FindStringSubmatch(c[2]); m != nil {
				fmt.Sscanf(m[1], "%d", &n)
			}
			celler = append(celler, strings.ToLower(reinsHTML(c[3])))
			spenn = append(spenn, n)
		}
		if len(celler) == 0 {
			continue
		}

		// Fyrste hovudradi: talet, med colspan yver artiklane. Fyrst i
		// radi stend gjerne kjønnet med rowspan — «neuter» — og den cella
		// er inga kolonna. Difor tek me berre med dei cellone som
		// verkeleg segjer eintal eller fleirtal.
		if kolonnor == nil && inneheld(celler, "singular") {
			// Fyrst i radi stend kjønnet med rowspan.
			for _, c := range celler {
				if k := norroentKjoen(c); k != "" {
					kjoen = k
				}
			}
			for i, c := range celler {
				if !strings.Contains(c, "singular") && !strings.Contains(c, "plural") &&
					!strings.Contains(c, "dual") {
					continue
				}
				for j := 0; j < spenn[i]; j++ {
					kolonnor = append(kolonnor, kol{tal: c})
				}
			}
			continue
		}
		// Andre hovudradi: bunden eller ubunden form.
		if kolonnor != nil && inneheld(celler, "indefinite") {
			j := 0
			for _, c := range celler {
				if !strings.Contains(c, "definite") || j >= len(kolonnor) {
					continue
				}
				kolonnor[j].art = c
				j++
			}
			continue
		}
		// Kropsrad: kasus fyrst, so formerne.
		if kolonnor == nil || len(celler) < 2 {
			continue
		}
		kasus := celler[0]
		for i, f := range celler[1:] {
			if i >= len(kolonnor) || f == "" || f == "—" || f == "-" {
				continue
			}
			s := wiktionarySlot(kasus, kolonnor[i].tal, kolonnor[i].art)
			if s == slotUkjend {
				continue
			}
			for _, del := range strings.Split(f, ",") {
				if d := strings.TrimSpace(del); d != "" {
					ut[s] = append(ut[s], d)
				}
			}
		}
	}
	return ut, kjoen
}

// norroentKjoen omset Wiktionary sitt kjønsnamn til vaart.
func norroentKjoen(s string) string {
	switch strings.TrimSpace(s) {
	case "neuter":
		return "inkjekjøn"
	case "masculine":
		return "hankjøn"
	case "feminine":
		return "hokjøn"
	}
	return ""
}

func inneheld(v []string, s string) bool {
	for _, x := range v {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// wiktionarySlot set kasus, tal og artikkel saman til ein slot.
func wiktionarySlot(kasus, tal, art string) slot {
	fleir := strings.Contains(tal, "plural")
	bunden := strings.Contains(art, "definite") && !strings.Contains(art, "indefinite")

	var rutene [4]slot
	switch {
	case strings.HasPrefix(kasus, "nominative"):
		rutene = [4]slot{eintUb, eintBu, fleirUb, fleirBu}
	case strings.HasPrefix(kasus, "accusative"):
		rutene = [4]slot{akkEintUb, akkEintBu, akkFleirUb, akkFleirBu}
	case strings.HasPrefix(kasus, "dative"):
		rutene = [4]slot{datEintUb, datEintBu, datFleirUb, datFleirBu}
	case strings.HasPrefix(kasus, "genitive"):
		rutene = [4]slot{genEintUb, genEintBu, genFleirUb, genFleirBu}
	default:
		return slotUkjend
	}
	i := 0
	if fleir {
		i += 2
	}
	if bunden {
		i++
	}
	return rutene[i]
}
