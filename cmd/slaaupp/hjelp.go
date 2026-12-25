package main

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// finnOppover leitar etter ein fil med den gjevne stigen inne i skrivc-treet.
// Han gjeng uppover baade frå arbeidsmappa og frå mappa der programfila
// sjølv ligg, so verktøyet verkar same kvar det vert kalla frå.
func finnOppover(relativ string) (string, bool) {
	var byrjingar []string
	if wd, err := os.Getwd(); err == nil {
		byrjingar = append(byrjingar, wd)
	}
	if exe, err := os.Executable(); err == nil {
		if lys, err := filepath.EvalSymlinks(exe); err == nil {
			exe = lys
		}
		byrjingar = append(byrjingar, filepath.Dir(exe))
	}

	for _, mappa := range byrjingar {
		for {
			kandidat := filepath.Join(mappa, relativ)
			if fi, err := os.Stat(kandidat); err == nil && !fi.IsDir() {
				return kandidat, true
			}
			upp := filepath.Dir(mappa)
			if upp == mappa {
				break
			}
			mappa = upp
		}
	}
	return "", false
}

// bufferMappa er der me leggja dei avleidde filerne våre — den upppakka
// ordbanken og dei henta ordlistorne frå Mållekken.
func bufferMappa() (string, error) {
	rot, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	mappa := filepath.Join(rot, "slaaupp")
	if err := os.MkdirAll(mappa, 0o755); err != nil {
		return "", err
	}
	return mappa, nil
}

// heimStig byter ut ein leidande ~ med heimemappa.
func heimStig(s string) string {
	if !strings.HasPrefix(s, "~/") {
		return s
	}
	heim, err := os.UserHomeDir()
	if err != nil {
		return s
	}
	return filepath.Join(heim, s[2:])
}

// jamnt samanliknar tvo ord utan aa bry seg um store og smaa bokstavar.
// Aasen skriv namnord med stor fyrstebokstav, brukaren gjer det sjeldan.
func jamnt(a, b string) bool { return strings.EqualFold(a, b) }

// utanAksent tek aksentane av ordet: «òg» vert «og», «fôr» vert «for».
// Ringen i «å» og prikkane i «ö» høyrer til bokstaven og vert verande.
func utanAksent(ord string) string {
	ut := strings.Map(func(r rune) rune {
		switch r {
		case '\u0300', '\u0301', '\u0302': // grav, akutt, tak
			return -1
		}
		return r
	}, norm.NFD.String(ord))
	return norm.NFC.String(ut)
}

// skrivemaatar gjev dei skrivemaatarne eit ord kann ha hjaa ei kjelda som
// ikkje deler skrivemaaten vaar.
//
// Me skriva landsmaal med «aa» — verktøyet heiter slaaupp — men ordbøkerne
// skriva «å». Slær ein upp «aake» i ei bok som kjenner «åke», fær ein
// ingen ting, og det er ikkje av di ordet vantar.
//
// Fyrste verdien er alltid ordet slik det vart skrive. Me byta ikkje ut,
// me leggja til: «aa» kann vera tvo bokstavar som høyra i hop («aake») og
// det kann vera tvo som ikkje gjer det («haandsaag» er greidt, men
// samansetningar kann bera ein «a» i fugi). Difor spyrja me paa baae.
func skrivemaatar(ord string) []string {
	ut := []string{ord}
	for _, bytt := range []struct{ fraa, til string }{
		{"aa", "å"}, {"Aa", "Å"}, {"AA", "Å"},
	} {
		if strings.Contains(ord, bytt.fraa) {
			if n := strings.ReplaceAll(ord, bytt.fraa, bytt.til); !finst(ut, n) {
				ut = append(ut, n)
			}
		}
	}
	// Andre vegen med: den som skriv «håke» skal ogso finna «haake».
	for _, bytt := range []struct{ fraa, til string }{{"å", "aa"}, {"Å", "Aa"}} {
		if strings.Contains(ord, bytt.fraa) {
			if n := strings.ReplaceAll(ord, bytt.fraa, bytt.til); !finst(ut, n) {
				ut = append(ut, n)
			}
		}
	}
	return ut
}

// avkort kuttar ei lang tydingslina, so eitt uppslag ikkje tek yver skjermen.
func avkort(s string, grense int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= grense {
		return s
	}
	return string(r[:grense-1]) + "…"
}

// listaAv skriv ei strengliste som «a, b, c», eller tom streng um ho er tom.
func listaAv(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return strings.Join(v, ", ")
}

// feilVantar er meldingi ei lokal kjelda gjev naar fila hennar ikkje finst.
func feilVantar(kva, kvar, raad string) error {
	return fmt.Errorf("fann ikkje %s (%s) — %s", kva, kvar, raad)
}

// talPaa skriv eit tal med eintal eller fleirtal etter seg.
func talPaa(n int, eint, fleir string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, eint)
	}
	return fmt.Sprintf("%d %s", n, fleir)
}

// Dette verktøyet er nærare ein lesar enn ei nettsida: det syner kva
// andre ordbøker segja, og daa skal ein alltid kunna gaa til kjelda og
// sjaa sjølv. Kvar kjelda hev ei adressa ein kann slaa ordet upp paa, og
// ho fylgjer med kvart svar.
//
// Ordbøkerne som ikkje stend her, er dei som ikkje hev nokon artikkel aa
// peika paa: Aasen ligg lokalt som tolka tekst, og ordbanken er ei
// fullformliste utan sider.
var kjeldeadresser = map[string]string{
	"ordbokapi.org":  "https://ordbokene.no/nno/bm,nn/",
	"Nynorskordboka": "https://ordbokene.no/nno/nn/",
	"Bokmålsordboka": "https://ordbokene.no/nno/bm/",
	// Norsk Ordbok ligg ikkje paa ordbokene.no. Adressa der gav 404 for
	// kvart einaste ord.
	"Norsk Ordbok":        "https://norsk-ordbok.no/nob/",
	"NAOB":                "https://naob.no/ordbok/",
	"SAOL":                "https://svenska.se/tre/?sok=",
	"Svensk ordbok":       "https://svenska.se/tre/?sok=",
	"Svenska Akademien":   "https://svenska.se/tre/?sok=",
	"Den Danske Ordbog":   "https://ordnet.dk/ddo/ordbog?query=",
	"Danske ordbøker":     "https://ordnet.dk/ddo/ordbog?query=",
	"Wiktionary":          "https://en.wiktionary.org/wiki/",
	"DanNet":              "https://ordnet.dk/ddo/ordbog?query=",
	"Føroysk orðabók":     "https://sprotin.fo/dictionaries?search=",
	"Norsk Ordbog 1873":   "https://www.ivaraasen.no/wiki/index.php?search=",
	"Mållekken":           "https://www.ivaraasen.no/wiki/index.php?search=",
	"Nasjonalbiblioteket": "https://www.nb.no/search?q=",
	"Wikiquote":           "https://nn.wikiquote.org/wiki/",
}

// kjeldeLenkje gjev adressa til artikkelen um ordet hjaa den kjelda.
func kjeldeLenkje(kjelde, ord string) string {
	if kjelde == "" || ord == "" {
		return ""
	}
	// Ei samla kjelda kann bera fleire namn: «SAOL, Svensk ordbok».
	// Fyrste namnet me kjenna, avgjer.
	for _, k := range strings.Split(kjelde, ",") {
		if grunn, ja := kjeldeadresser[strings.TrimSpace(k)]; ja {
			return grunn + url.QueryEscape(ord)
		}
	}
	return ""
}

// nettNamn er det me kalla oss sjølve naar me spyrja ei teneste yver nettet.
const nettNamn = "slaaupp/1.0 (skrivc; personleg ordboksuppslag)"

// stuttformer er dei forkortingarne ordbøkerne skriva i etymologifelti.
//
// Norsk Ordbok skriv «mellomlågtysk sm o s I behov jfr bo». Det er ikkje
// ei setning, det er ein kode.
//
// Berre dei me er visse paa stend her, og einbokstavs-kodar stend ikkje i
// det heile. Grunnen er «sm o s»: skriv ein ut «o» til «og» og «s» til
// «sjå» kvar for seg, fær ein «sm og sjå», og det er ei setning me hev
// funne paa. Formelen er eitt heile, og me veit ikkje kva «sm» er. Daa
// skal han standa som han stend — merkt som ein kode, ikkje umsett til
// noko han kanskje ikkje tyder.
var stuttformer = map[string]string{
	"jf": "jamfør", "jfr": "jamfør", "jff": "jamfør",
	"smh": "samanheng", "sms": "samansetning",
	"eg": "eigenleg", "opph": "opphavleg", "avl": "avleidd",
	"mlt": "mellomlågtysk", "lty": "lågtysk", "nty": "nedertysk",
	"norr": "norrønt", "nrr": "norrønt", "gno": "gamalnorsk",
	"mogl": "mogleg", "påv": "påverknad",
	"tyd": "tyding", "bet": "betydning",
	"mfl": "med fleire", "osv": "og so vidare",
	"dvs": "det vil segja", "bla": "mellom anna",
}

var stuttordRe = regexp.MustCompile(`\pL[\pL']*\.?`)

// utvidStuttform skriv dei forkortingarne me kjenna ut i fulle ord.
//
// Ord med stor fyrstebokstav vert ikkje rørde — «I behov» er homografen,
// ikkje forkortingi «i».
func utvidStuttform(tekst string) string {
	return stuttordRe.ReplaceAllStringFunc(tekst, func(ord string) string {
		reint := strings.TrimSuffix(ord, ".")
		if reint == "" || reint[0] >= 'A' && reint[0] <= 'Z' {
			return ord
		}
		if full, ja := stuttformer[strings.ToLower(reint)]; ja {
			return full
		}
		return ord
	})
}

// ukjendKode er ein kort, reint smaaskriven kode me ikkje kann tyda: «sm»,
// «o», «s» der dei stend som eigne ord. Dei skal merkjast som kodar so
// lesaren ikkje les deim som ord.
var ukjendKode = regexp.MustCompile(`(^|[\s(])(sm|o|s|m|t|f|fp|ett|vel|pl|sg)([\s.,;)]|$)`)

// tilvisingRe finn ei tilvising til eit anna uppslagsord: formelen, og so
// ordet det gjeng til.
var tilvisingRe = regexp.MustCompile(`(?i)\b(sm\s+o\s+s|jamfør|jamfor|jfr|jf\.?|sjå|sjaa|see|se)\s+((?:I{1,3}\s+)?\p{L}[\p{L}\-']{1,24})`)

var htmlMerke = regexp.MustCompile(`<[^>]*>`)

// reinsHTML tek merkingi av ein tekstbit og rettar upp att dei vanlegaste
// teiknkodarne. Baade svenska.se og Wiktionary sende HTML midt i felti sine.
func reinsHTML(s string) string {
	s = htmlMerke.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

// homografMerke skriv homografnummeret som ei hevi tala, slik ordbøkerne
// sjølve gjera det: bok¹, bok².
func homografMerke(n int) string {
	if n <= 0 {
		return ""
	}
	hev := []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")
	var ut []rune
	for _, s := range fmt.Sprint(n) {
		ut = append(ut, hev[s-'0'])
	}
	return string(ut)
}

// bufferFil gjev stigen til ei bufferfil for eitt uppslag. Namnet vert
// reinska, so eit ord med skraastrek eller punktum ikkje kann skriva
// utanfor buffermappa.
func bufferFil(bolk, ord string) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	return filI(mappa, bolk, ord)
}

// filI er det same i ei onnor mappa.
func filI(mappa, bolk, ord string) (string, error) {
	under := filepath.Join(mappa, bolk)
	if err := os.MkdirAll(under, 0o755); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, r := range strings.ToLower(ord) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == 'æ', r == 'ø', r == 'å', r == '-':
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "_%x", r)
		}
	}
	if b.Len() == 0 || b.Len() > 120 {
		return "", fmt.Errorf("uhøvelegt filnamn")
	}
	return filepath.Join(under, b.String()+".html"), nil
}

// vaneFil er bufferFil for eit ord med smaa bokstavar, og elles tom:
// filnamnet skil ikkje «Per» fraa «per», og det gjer sume av tenarane.
func vaneFil(bolk, ord string) string {
	if ord != strings.ToLower(ord) {
		return ""
	}
	stig, err := bufferFil(bolk, ord)
	if err != nil {
		return ""
	}
	return stig
}

func osLes(stig string) ([]byte, error) { return os.ReadFile(stig) }

func osSkriv(stig string, innhald []byte) {
	// Feilar skrivingi, er det berre bufferen som gjeng tapt.
	// Ho vert bytt i eitt tak, so ingen les ei halv fil.
	f, err := os.CreateTemp(filepath.Dir(stig), ".ny-*")
	if err != nil {
		return
	}
	_, err = f.Write(innhald)
	if err = errors.Join(err, f.Chmod(0o644), f.Close()); err == nil {
		err = os.Rename(f.Name(), stig)
	}
	if err != nil {
		os.Remove(f.Name())
	}
}
