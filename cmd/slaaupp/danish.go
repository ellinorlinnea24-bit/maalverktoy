package main

// Kva ord eit gamalt dansk ord er: grunnorda paa dansk, og kva kvart av
// deim heiter paa norsk.
//
//	GET /danish?word=Svig
//	{"word":"Svig","lemmas":[{"lemma":"svig","class":"namnord",
//	 "norwegian":["svik","svig"]}]}
//
// Ibsen og Aasen skreiv dansk. Slær ein upp «Svig» i ei norsk ordbok,
// svarar ho med ordet for ein kvist, av di det norske ordet for det same
// er «svik». Alt her ligg paa maskina og spyr ingen paa nettet: den
// danske fullformlista løyser upp bøygde former, reglane under gissar
// paa norsk staving, og Norsk Ordbank og Aasen segjer kva gissing som er
// eit ord. Aasen veg tyngst: han forklaara dei norske ordi paa dansk, so
// «Svik» stend hjaa honom med tydingi «Svig».

import (
	"cmp"
	"context"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// danishLemma er eitt grunnord, og det likaste norske ordet fyrst.
type danishLemma struct {
	Lemma     string   `json:"lemma"`
	Class     string   `json:"class"`
	Norwegian []string `json:"norwegian,omitempty"`
	// Tail er sann naar dette berre er sisteleden i ordet. Det heile
	// ordet stend daa fyre, gissa.
	Tail  bool `json:"tail,omitempty"`
	class ordklassa
}

func danishRoute(limit time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		word := strings.TrimSpace(r.URL.Query().Get("word"))
		if word == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		ctx, stop := context.WithTimeout(r.Context(), limit)
		defer stop()
		lemmas, err := danishLemmas(ctx, word)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", jsonSlag)
		if err := json.NewEncoder(w).Encode(struct {
			Word   string        `json:"word"`
			Lemmas []danishLemma `json:"lemmas"`
		}{word, lemmas}); err != nil {
			log.Println("danish:", err)
		}
	}
}

// danishClass les ordklassa slik DDO og ODS skriv henne.
func danishClass(s string) ordklassa {
	fyrste, _, _ := strings.Cut(s, " ")
	switch fyrste {
	case "sb.", "sb.pl.", "egennavn", "propr.":
		return klasseNamnord
	case "vb.", "v.", "præt.":
		return klasseGjerningord
	case "adj.", "part.":
		return klasseKjenneord
	case "præp.":
		return klassePreposisjon
	case "konj.", "infinitivpartikel":
		return klasseBindeord
	case "udråbsord", "lydord":
		return klasseInterjeksjon
	case "num.":
		return klasseDeterminativ
	}
	return lesKlassa(fyrste)
}

// oldSpelling er stavingi fyre 1900 og 1948, og den nye. Kvar regel er
// ei gissing, so baade ordet med og utan byte vert leita etter.
var oldSpelling = []struct{ old, now string }{
	{"aa", "å"}, {"kjæ", "kæ"}, {"gjæ", "gæ"}, {"kjø", "kø"},
	{"gjø", "gø"}, {"gje", "ge"}, {"kje", "ke"}, {"øi", "øj"},
	{"ei", "ej"}, {"ai", "aj"}, {"qv", "kv"}, {"x", "ks"},
	{"ph", "f"}, {"th", "t"}, {"ee", "e"}, {"uu", "u"}, {"ii", "i"},
	{"ld", "ll"}, {"nd", "nn"},
}

// oldForms er bøygde former som reglane ikkje når, og som liknar eit anna
// ord: «de vare» er «de var».
var oldForms = map[string]string{"vare": "var", "ere": "er",
	"længer": "længere", "stakkers": "stakkels",
	"vidre": "videre", "herr": "herre", "till": "til",
	"troer": "tror", "trode": "troede", "minds": "mindes",
	"vilde":  "ville",
	"skulde": "skulle", "kunde": "kunne", "kommen": "kommet",
	"gåt": "gået", "ståt": "stået", "fåt": "fået"}

const (
	mostSpellings = 96
	shortestTail  = 4
	mostNorwegian = 3
	mostLemmas    = 6
)

// spellings gjev dei nye stavingane eit gamalt ord kann ha, og kor mange
// gissingar kvar av deim er. «aa» for «å» er ikkje noko gissing.
func spellings(word string) map[string]int {
	// Aksenten i «véd» og «sér» syner berre at vokalen er lang.
	word = strings.ReplaceAll(strings.ToLower(word), "é", "e")
	ut := map[string]int{word: 0}
	apply := func(rule func(string) string, price int) {
		for _, s := range slices.Sorted(maps.Keys(ut)) {
			n, t := ut[s], rule(s)
			if t == s || len(ut) >= mostSpellings {
				continue
			}
			if old, ok := ut[t]; !ok || n+price < old {
				ut[t] = n + price
			}
		}
	}
	for _, r := range oldSpelling {
		price := 1
		if r.old == "aa" {
			price = 0
		}
		apply(func(s string) string {
			return strings.ReplaceAll(s, r.old, r.now)
		}, price)
	}
	// «tætt» for «tæt», og «Byggden» for «bygden».
	apply(func(s string) string {
		r := []rune(s)
		if n := len(r); n > 2 && r[n-1] == r[n-2] {
			return string(r[:n-1])
		}
		return s
	}, 1)
	apply(func(s string) string {
		return string(slices.Compact([]rune(s)))
	}, 2)
	// Fortid paa vers: «leved» for «levede», og «behøvte».
	apply(func(s string) string {
		if r, ok := strings.CutSuffix(s, "ed"); ok {
			return r + "ede"
		}
		if r, ok := strings.CutSuffix(s, "te"); ok {
			return r + "ede"
		}
		return s
	}, 2)
	// Fleirtalsformene «bleve» og «gaae».
	apply(func(s string) string {
		if utf8.RuneCountInString(s) > 2 {
			return strings.TrimSuffix(s, "e")
		}
		return s
	}, 5)
	// «skemt» for «skæmt», og «hæftig» for «heftig».
	apply(func(s string) string {
		return strings.Replace(s, "e", "æ", 1)
	}, 3)
	apply(func(s string) string {
		return strings.Replace(s, "æ", "e", 1)
	}, 3)
	if f := oldForms[strings.ReplaceAll(word, "aa", "å")]; f != "" {
		ut[f] = 0
	}
	return ut
}

// foldDanish er ei staving som er lik for gamalt og nytt.
func foldDanish(s string) string {
	s = strings.ToLower(s)
	for _, r := range oldSpelling {
		if r.old != "ld" && r.old != "nd" {
			s = strings.ReplaceAll(s, r.old, r.now)
		}
	}
	return s
}

// danishLemmas finn grunnorda til word, det vanlegaste fyrst.
func danishLemmas(ctx context.Context, word string) ([]danishLemma,
	error) {
	ddo, err := danskKlar(ctx, ddoURL, ddoBuffer)
	if err != nil {
		return nil, err
	}
	guess := spellings(word)
	// Delingane av eit samansett ord: hovudet lyt vera eit ord, det òg.
	type split struct {
		head, tail string
		price      int
	}
	var splits []split
	for _, s := range slices.Sorted(maps.Keys(guess)) {
		if guess[s] >= 5 {
			continue
		}
		r := []rune(s)
		for i := 3; len(r)-i >= shortestTail; i++ {
			splits = append(splits, split{string(r[:i]),
				string(r[i:]), guess[s]})
		}
		for _, j := range joined {
			rest, ok := strings.CutPrefix(s, j)
			if ok && utf8.RuneCountInString(rest) > 2 {
				splits = append(splits, split{j, rest,
					guess[s]})
			}
		}
	}
	want := map[string]bool{}
	for s := range guess {
		want[s] = true
	}
	for _, s := range splits {
		want[s.head], want[s.tail] = true, true
		want[strings.TrimSuffix(s.head, "s")] = true
	}
	found := map[string][]danishLemma{}
	forms, err := ddoTable(ddo)
	if err != nil {
		return nil, err
	}
	var rows []int32
	for s := range want {
		rows = append(rows, forms.find(0, s)...)
	}
	slices.Sort(rows) // rekkja i fila
	for _, i := range rows {
		f := forms.row(i)
		form := strings.ToLower(f[0])
		if strings.HasPrefix(f[1], "-") ||
			strings.HasSuffix(f[1], "-") {
			continue
		}
		c := danishClass(f[3])
		// «VAR» er ei stytting, og ikkje «var».
		if c == klasseUkjend || utf8.RuneCountInString(f[1]) > 1 &&
			f[1] == strings.ToUpper(f[1]) {
			continue
		}
		l := danishLemma{Lemma: f[1], Class: c.namn(), class: c}
		if !slices.ContainsFunc(found[form], l.same) {
			found[form] = append(found[form], l)
		}
	}
	best := -1
	var ut []danishLemma
	for s, n := range guess {
		if len(found[s]) == 0 || best >= 0 && n > best {
			continue
		}
		if n != best {
			best, ut = n, nil
		}
		for _, l := range found[s] {
			if !slices.ContainsFunc(ut, l.same) {
				ut = append(ut, l)
			}
		}
	}
	if len(ut) == 0 {
		if ut, err = odsLemmas(ctx, guess); err != nil {
			return nil, err
		}
	}
	if len(ut) == 0 {
		longest := 0
		for _, s := range splits {
			// Lengste halen vinn, og so den med minst gissing.
			n := 10*utf8.RuneCountInString(s.tail) - s.price
			if n < longest || found[s.head] == nil &&
				!slices.Contains(joined, s.head) &&
				found[strings.TrimSuffix(s.head, "s")] == nil {
				continue
			}
			var tail []danishLemma
			for _, l := range found[s.tail] {
				if slices.Contains(joined, s.head) &&
					l.class == klasseGjerningord {
					continue
				}
				heilt := l
				heilt.Lemma, l.Tail = s.head+l.Lemma, true
				// «iaften» er tvo ord, og ikkje eit samansett.
				if !slices.Contains(joined, s.head) {
					tail = append(tail, heilt)
				}
				tail = append(tail, l)
			}
			if len(tail) > 0 {
				longest, ut = n, tail
			}
		}
	}
	key := aasenKeyNow()
	ut = withoutRare(ut, key)
	slices.SortFunc(ut, func(a, b danishLemma) int {
		if a.Tail != b.Tail {
			return map[bool]int{false: -1, true: 1}[a.Tail]
		}
		return cmp.Or(
			cmp.Compare(key.count(b.Lemma), key.count(a.Lemma)),
			strings.Compare(a.Lemma, b.Lemma),
			strings.Compare(a.Class, b.Class))
	})
	ut = ut[:min(len(ut), mostLemmas)]
	for i := range ut {
		ut[i].Norwegian = norwegian(ctx, ut[i].Lemma, word,
			ut[i].class, key)
	}
	return ut, nil
}

// Eit ord som er so mykje sjeldnare enn eit anna med same forma, er ikkje
// det Ibsen meinte: «alle» er aldri fleire alléar.
const (
	muchRarer  = 50
	commonTail = 10 // «kers» er ikkje sisteleden i «stakkers»
)

func withoutRare(ll []danishLemma, key *aasenKey) (ut []danishLemma) {
	if len(key.counts) == 0 {
		return ll
	}
	most := 0
	for _, l := range ll {
		most = max(most, key.count(l.Lemma))
	}
	for i, l := range ll {
		tail := l
		if i+1 < len(ll) && ll[i+1].Tail {
			tail = ll[i+1] // det heile ordet fylgjer sisteleden
		}
		if tail.Tail {
			if key.count(tail.Lemma) >= commonTail {
				ut = append(ut, l)
			}
		} else if key.count(l.Lemma)*muchRarer >= most {
			ut = append(ut, l)
		}
	}
	return ut
}

func (l danishLemma) same(m danishLemma) bool {
	return l.Lemma == m.Lemma && l.class == m.class
}

// odsLemmas spyr den historiske ordboki, som berre hev grunnformene.
func odsLemmas(ctx context.Context, guess map[string]int) ([]danishLemma,
	error) {
	ods, err := danskKlar(ctx, odsURL, odsBuffer)
	if err != nil {
		return nil, err
	}
	t, err := odsTable(ods)
	if err != nil {
		return nil, err
	}
	var rows []int32
	for s, n := range guess {
		if n < 5 {
			rows = append(rows, t.find(0, s)...)
		}
	}
	slices.Sort(rows)
	var ut []danishLemma
	for _, i := range rows {
		f := t.row(i)
		s := strings.ToLower(f[0])
		c := danishClass(f[2])
		l := danishLemma{Lemma: strings.ReplaceAll(s, "aa", "å"),
			Class: c.namn(), class: c}
		if c != klasseUkjend && !slices.ContainsFunc(ut, l.same) {
			ut = append(ut, l)
		}
	}
	return ut, nil
}

// ---- Aasen som nykel ----

// aasenKey er Norsk Ordbog snudd: kva danske ord Aasen forklaara kvart
// norske ord med, og kor tidt eit dansk ord stend i forklaaringane.
type aasenKey struct {
	entries map[string][]aasenEntry // etter foldNorwegian
	counts  map[string]int          // etter foldDanish
}

type aasenEntry struct {
	class  ordklassa
	senses []string // foldDanish: orda fremst i kvar tyding
	fyrst  string   // det aller fyrste ordet
}

var aasenKeys struct {
	sync.Mutex
	path string
	when time.Time
	key  *aasenKey
}

// aasenKeyNow les nykelen fyrste gongen, og att naar fila er ny. Vantar
// fila, er han tom, og reglane og Ordbanken raar aaleine.
func aasenKeyNow() *aasenKey {
	path, err := finnAasen()
	if err != nil {
		return &aasenKey{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return &aasenKey{}
	}
	aasenKeys.Lock()
	defer aasenKeys.Unlock()
	if k := &aasenKeys; k.key == nil || k.path != path ||
		!k.when.Equal(fi.ModTime()) {
		k.path, k.when, k.key = path, fi.ModTime(), readAasenKey(path)
	}
	return aasenKeys.key
}

func readAasenKey(path string) *aasenKey {
	k := &aasenKey{entries: map[string][]aasenEntry{},
		counts: map[string]int{}}
	file, err := os.Open(path)
	if err != nil {
		return k
	}
	defer file.Close()
	for dec := json.NewDecoder(file); ; {
		var a aasenOrd
		if dec.Decode(&a) != nil {
			return k
		}
		for _, w := range words(a.Tyding) {
			k.counts[foldDanish(w)]++
		}
		e := aasenEntry{class: lesKlassa(a.Slag)}
		if strings.HasPrefix(a.Tyding, "–") {
			a.Tyding = "" // berre ei tilvising
		}
		for _, t := range aasenTydingar(a.Tyding) {
			e.senses = append(e.senses, senseHeads(t)...)
		}
		if len(e.senses) > 0 {
			e.fyrst = e.senses[0]
		}
		n := foldNorwegian(a.Ord)
		k.entries[n] = append(k.entries[n], e)
	}
}

func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r)
	})
}

// senseHeads er dei einslege ordi ei tyding byrjar med: «at vide, kjende»
// gjev «vide» og «kjende».
func senseHeads(t string) (ut []string) {
	t, _, _ = strings.Cut(t, ".")
	for _, d := range strings.FieldsFunc(t, func(r rune) bool {
		return strings.ContainsRune(",;:", r)
	}) {
		w := words(d)
		if len(w) == 2 && slices.Contains([]string{"at", "en",
			"et", "ogsaa"}, strings.ToLower(w[0])) {
			w = w[1:]
		}
		if len(w) == 1 {
			ut = append(ut, foldDanish(w[0]))
		}
	}
	return ut
}

func (k *aasenKey) count(danish string) int {
	return k.counts[foldDanish(danish)]
}

// foldNorwegian gjer Aasen si staving og den nye like: «vita» og «vite»,
// «Maate» og «måte».
func foldNorwegian(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "aa", "å")
	if r, ok := strings.CutSuffix(s, "a"); ok {
		s = r + "e"
	}
	return s
}

// weight er kor godt Aasen høver med at danish heiter word paa norsk:
// stort naar han forklaarar word med danish, og under null naar han hev
// word, men forklaarar det med noko anna.
func (k *aasenKey) weight(word, danish string, c ordklassa) float64 {
	d := foldDanish(danish)
	ut := 0.0
	for _, e := range k.entries[foldNorwegian(word)] {
		if e.class != c || len(e.senses) == 0 {
			continue
		}
		switch {
		case e.fyrst == d:
			return 8
		case slices.Contains(e.senses, d):
			ut = 6
		case ut == 0:
			ut = -3
		}
	}
	return ut
}

// ---- dansk til norsk ----

// norwegianOnly er ord reglane ikkje når, sume berre i éi klassa.
var norwegianOnly = map[string]string{
	"tage": "ta", "give": "gi", "blive": "bli", "have": "ha",
	"lade": "la", "sige": "si", "bede": "be", "moder": "mor",
	"fader": "far", "broder": "bror", "sprog": "språk", "kold": "kald",
	"bjerg": "berg", "råbe": "rope", "efter": "etter", "drage": "dra",
	"træde": "tre", "hoved": "hode", "mor": "mor", "turde": "tore",
	"nogen": "noen", "noget": "noe", "igen": "igjen", "billede": "bilde",
	"endnu": "ennå", "skæbne": "skjebne", "forbyde": "forby",
	"byde": "by", "være": "være", "ride": "ri", "glide": "gli",
	"vride": "vri", "gnide": "gni", "svide": "svi", "brand": "brann",
	"igennem": "igjennom", "gennem": "gjennom", "måske": "kanskje",
	"tusinde": "tusen", "aldrig": "aldri", "kanske": "kanskje",
	"lave": "lage", "væk": "vekk", "klæde/gjerningord": "kle",
	"klæde/namnord": "klær",
}

// joined er smaaord som stod samanskrivne med ordet etter: «iaften».
var joined = []string{"i", "til", "på", "ad", "af", "om", "for", "fra"}

type turn struct {
	to     string
	weight float64
}

// turns er det ein bokstav kann verta til paa norsk, med det likaste
// fyrst: «g» etter vokal er tidt «k» (bog, bok), men ikkje alltid (dag).
func turns(r []rune, i int, class ordklassa) (n int, ut []turn) {
	at := func(j int) rune {
		if j < 0 || j >= len(r) {
			return 0
		}
		return r[j]
	}
	vowel := func(c rune) bool {
		return strings.ContainsRune("aeiouyæøå", c) && c != 0
	}
	c, neste := r[i], at(i+1)
	rest := string(r[i:])
	switch {
	case rest == "hed":
		return 3, []turn{{"het", 1}}
	case rest == "løs" && i > 1:
		return 3, []turn{{"løs", 1}}
	case i > 1 && (rest == "ighed" ||
		rest == "ig" && class == klasseKjenneord):
		return 2, []turn{{"ig", 1}}
	case i == 0 && strings.HasPrefix(rest, "bag") && len(r) > 5:
		return 3, []turn{{"bak", 1}, {"bag", 0}}
	case i == 0 && strings.HasPrefix(rest, "af") && at(2) != 't':
		return 2, []turn{{"av", 1}, {"af", 0}}
	case strings.HasPrefix(rest, "op") && len(r) > i+3 &&
		!vowel(at(i+2)) && (i == 0 || string(r[:i]) == "gen"):
		return 2, []turn{{"opp", .8}, {"op", 0}}
	case strings.HasPrefix(rest, "kend"):
		return 4, []turn{{"kjenn", 1}, {"kend", 0}}
	case strings.HasPrefix(rest, "sinds"):
		return 5, []turn{{"sinns", 1}, {"sinds", 0}}
	case strings.HasPrefix(rest, "nds"):
		return 3, []turn{{"ns", .5}, {"nds", .4}, {"nns", .4}}
	case c == 'g' && neste == 't':
		return 2, []turn{{"kt", .9}, {"gt", .1}}
	case (c == 'n' || c == 'l') && neste == 'd':
		return 2, []turn{{string([]rune{c, c}), .5},
			{string([]rune{c, 'd'}), .4}}
	case c == 'e' && neste == 'j':
		return 2, []turn{{"ei", .8}, {"eg", .3}}
	case c == 'ø' && neste == 'j':
		return 2, []turn{{"øy", .8}, {"øye", 0}}
	case c == 'a' && neste == 'j':
		return 2, []turn{{"ai", .5}, {"aj", 0}}
	case (c == 'k' || c == 'g') && neste == 'æ':
		k := string(c)
		return 2, []turn{{k + "jæ", .5}, {k + "je", .5}}
	case (c == 'k' || c == 'g') && neste == 'ø':
		return 2, []turn{{string(c) + "jø", 1}}
	case (c == 'k' || c == 'g') && i == 0 && neste == 'e':
		return 2, []turn{{string(c) + "je", .5}, {string(c) + "e", .4}}
	case c == 'd' && neste == 'd':
		return 2, []turn{{"tt", .4}, {"dd", .4}}
	case c == 'æ':
		return 1, []turn{{"e", .5}, {"æ", .4}}
	case strings.ContainsRune("bdg", c) && vowel(at(i-1)) &&
		(neste == 0 || neste == 's' || vowel(neste)):
		// d vert verande so tidt som han skifter: tid, blod, nåde.
		hard := map[rune]turn{'b': {"p", .45}, 'd': {"t", .35},
			'g': {"k", .45}}[c]
		ut = []turn{hard, {string(c), .4}}
		if neste == 0 {
			ut = append(ut, turn{string([]rune{c, c}), .1})
		}
		return 1, ut
	case i == len(r)-1 && vowel(at(i-1)) && !vowel(at(i-2)) &&
		strings.ContainsRune("rs", c):
		return 1, []turn{{string(c), .4}, {string([]rune{c, c}), .1}}
	case i == len(r)-1 && vowel(at(i-1)) && !vowel(at(i-2)) &&
		strings.ContainsRune("ptkmnlf", c):
		return 1, []turn{{string([]rune{c, c}), .4}, {string(c), .4}}
	}
	return 1, []turn{{string(c), 0}}
}

const mostGuesses = 64

// norwegian gjev det danske grunnordet paa norsk, det likaste fyrst.
// printed er ordet i boki: stundom skreiv Ibsen det paa norsk («uviss»).
func norwegian(ctx context.Context, danish, printed string, c ordklassa,
	key *aasenKey) []string {
	printed = strings.ToLower(printed)
	r := []rune(strings.ToLower(danish))
	guess := []turn{{"", 0}}
	for i := 0; i < len(r); {
		n, tt := turns(r, i, c)
		var neste []turn
		for _, g := range guess {
			for _, t := range tt {
				neste = append(neste, turn{g.to + t.to,
					g.weight + t.weight})
			}
		}
		slices.SortStableFunc(neste, func(a, b turn) int {
			return cmp.Compare(b.weight, a.weight)
		})
		guess, i = neste[:min(len(neste), mostGuesses)], i+n
	}
	same := func(g turn) bool { return g.to == string(r) }
	if !slices.ContainsFunc(guess, same) {
		guess = append(guess, turn{string(r), 0})
	}
	stig, former, lemma, ok := ordbankFiles(ctx)
	for i, g := range guess {
		guess[i].weight += key.weight(g.to, danish, c)
		if g.to == printed && printed != string(r) {
			guess[i].weight += 4
		}
		if ok && inOrdbank(ctx, stig, former, lemma, g.to, c) {
			guess[i].weight += 3
		}
	}
	if n := cmp.Or(norwegianOnly[string(r)],
		norwegianOnly[string(r)+"/"+c.namn()]); n != "" {
		guess = append(guess, turn{n, 20})
	}
	slices.SortStableFunc(guess, func(a, b turn) int {
		return cmp.Compare(b.weight, a.weight)
	})
	var ut []string
	for _, g := range guess {
		if !slices.Contains(ut, g.to) && len(ut) < mostNorwegian {
			ut = append(ut, g.to)
		}
	}
	// Det danske ordet sjølv er alltid med: tidt er det norskt òg.
	if !slices.Contains(ut, string(r)) {
		ut = append(ut, string(r))
	}
	return ut
}

// ordbankFiles er fila og indeksane, og ok er falsk naar dei vantar.
func ordbankFiles(ctx context.Context) (stig, former, lemma string,
	ok bool) {
	stig, err := ordbankKlar(ctx)
	if err != nil {
		return "", "", "", false
	}
	former, lemma, ok = ordbankIndeksKlar(ctx, stig)
	return stig, former, lemma, ok
}

func inOrdbank(ctx context.Context, stig, former, lemma, word string,
	c ordklassa) bool {
	rows, _ := ordbankViaIndeks(ctx, stig, former, lemma, word)
	return slices.ContainsFunc(rows, func(r rad) bool {
		tag, _, _ := strings.Cut(r.tagg, " ")
		return r.lemma == word && lesKlassa(tag) == c
	})
}
