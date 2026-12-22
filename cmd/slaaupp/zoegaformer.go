package main

import (
	"strings"
	"unicode"
)

// Formene i Zoëga. Norrønt bøygjer mykje, og eit ord i eit kvad stend
// sjeldan slik det stend i ordboki: «brǫndum» er brandr, «skyli» er
// skulu. Zoëga prentar hovudformene («geng; gekk, gengum; genginn»),
// og or deim og ordklassa reknar me ut resten, éin gong, naar boki
// vert lesi. So er eit uppslag eit oppslag i ei tabell.
//
// Reknestykket gjev nokre former for mykje («*góðast»). Det gjer
// inkje: ingen slær upp ei form som ikkje finst.

const (
	rangOrd   = iota // uppslagsordet sjølv
	rangFast         // ei form fraa lista under (pronomen, vera)
	rangHovud        // ei hovudform Zoëga prentar
	rangRekna        // ei form me hev rekna ut
	rangLaus         // ei rekna form av eit ord utan kjend bøygning
	rangHeng         // noko hekk paa ordet: -sk, -inn, -at, -k
)

// jamnZoega gjev ei stavemaate aa leita etter. Edda-utgaavone skil ǫ
// og ø, Zoëga skriv ö for baae.
var jamnZoega = strings.NewReplacer("ǫ", "ö", "ø", "ö", "œ", "æ",
	"alf", "álf", "ulf", "úlf", "olk", "ólk", "olg", "ólg",
	"ę", "e", "ǿ", "æ", "ǽ", "æ", "’", "", "'", "", "-", "")

func jamnNorroent(s string) string {
	return jamnZoega.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// hovudformer les parentesen etter uppslagsordet. «-ir» er ei ending
// paa stomnen, «~u» er uppslagsordet med noko attaat.
func hovudformer(ord, parentes string) []string {
	var ut []string
	for _, f := range strings.FieldsFunc(parentes, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '-' && r != '~'
	}) {
		switch {
		case f == "or" || f == "and" || f == "with" || f == "pl" ||
			f == "gen" || f == "dat" || f == "acc" || f == "the":
			continue
		case strings.HasPrefix(f, "~"):
			f = ord + f[1:]
		case strings.HasPrefix(f, "-"):
			f = stomn(jamnNorroent(ord)) + f[1:]
		}
		ut = append(ut, f)
	}
	return ut
}

// stomn tek av endingi i nominativ eintal eller infinitiv.
func stomn(s string) string {
	for _, e := range []string{"ll", "nn"} {
		if strings.HasSuffix(s, e) && len(s) > 4 {
			return s[:len(s)-1]
		}
	}
	for _, e := range []string{"r", "i", "a"} {
		if strings.HasSuffix(s, e) && len(s) > 2 {
			return s[:len(s)-1]
		}
	}
	return s
}

// uljod er u-umljoden: a vert ö under trykk og u elles (land -> lönd,
// kallað -> kölluð).
func uljod(s string) string {
	r := []rune(s)
	fyrste := true
	sist := -1
	for i, c := range r {
		if strings.ContainsRune("aáeéiíoóuúyýæö", c) {
			sist = i
		}
	}
	if sist < 0 || r[sist] != 'a' {
		return s
	}
	for i, c := range r {
		if !strings.ContainsRune("aáeéiíoóuúyýæö", c) {
			continue
		}
		if c == 'a' {
			if fyrste {
				r[i] = 'ö'
			} else {
				r[i] = 'u'
			}
		}
		fyrste = false
	}
	return string(r)
}

var ijodar = map[rune]rune{'a': 'e', 'á': 'æ', 'o': 'y', 'ó': 'æ',
	'u': 'y', 'ú': 'ý'}

// ijod er i-umljoden i siste stavingi: vár- -> vær- (væri).
func ijod(s string) string {
	r := []rune(s)
	for i := len(r) - 1; i >= 0; i-- {
		if n, ok := ijodar[r[i]]; ok {
			r[i] = n
			return string(r)
		}
		if strings.ContainsRune("eéiíyýæö", r[i]) {
			return s
		}
	}
	return s
}

var (
	endNamnord = map[string]string{
		"m.": " r s i ar ir a um u na",
		"f.": " ar ir u um a na i r",
		"n.": " s i a um u na",
	}
	endKjenneord = " r an um s ir a ar t tt u ri rar ra i ari ara " +
		"arum astr ast asta astan astir astar astum ostum ost"
	endInn = "inn in it ins num nir nar na nu ni inni innar inna " +
		"an"
	endNotid = " a i ir r um im ið it andi anda"
	endKasta = "a ar i ir um ið aði aðir uðum uðuð uðu að aðr aðar " +
		"aðan aða uð aðs aðir andi anda"
	endFortid = "a i ir um im uð ið u"
)

// former gjev alle formene me kann rekna ut for artikkelen.
func (z zoegaOrd) former() []string {
	var ut []string
	legg := func(st, endingar string) {
		for _, e := range strings.Split(endingar, " ") {
			ut = append(ut, st+e)
			if e == "" || e[0] == 'u' || e == "ostum" ||
				e == "ost" {
				ut = append(ut, uljod(st)+e)
			}
		}
	}
	// partisipp og kjenneord: endar ordet paa -inn, bøygjest det for seg.
	kjenne := func(s string) {
		if st, ok := strings.CutSuffix(s, "inn"); ok {
			legg(st, endInn)
			return
		}
		legg(stomn(s), endKjenneord)
	}
	lemma := jamnNorroent(z.Ord)
	switch z.Slag {
	case "m.", "f.", "n.":
		e := endNamnord[z.Slag]
		legg(stomn(lemma), e)
		if z.Slag != "m." {
			legg(lemma, e)
		}
		for _, h := range z.Hovud {
			if h = jamnNorroent(h); !z.kannHeita(h) {
				continue
			}
			for _, av := range strings.Fields("ar ir s r i a") {
				if st, ok := strings.CutSuffix(h, av); ok &&
					len(st) > 1 {
					legg(st, e)
					break
				}
			}
		}
	case "a.", "pp.", "pr. p.":
		kjenne(lemma)
		for _, h := range z.Hovud {
			if h = jamnNorroent(h); strings.HasSuffix(h, "an") {
				legg(strings.TrimSuffix(h, "an"), endKjenneord)
			}
		}
	case "v.":
		inf := strings.TrimSuffix(strings.TrimSuffix(lemma, "st"), "sk")
		st := strings.TrimSuffix(inf, "a")
		legg(st, endNotid)
		if k, ok := strings.CutSuffix(st, "j"); ok {
			legg(k, " r ið i ir")
		}
		for _, h := range z.Hovud {
			h = jamnNorroent(h)
			if h != "að" && !z.kannHeita(h) {
				continue
			}
			switch {
			case h == "að" || h == inf+"ð":
				legg(st, endKasta)
			case strings.HasSuffix(h, "um"):
				f := strings.TrimSuffix(h, "um")
				legg(f, "um uð u")
				legg(ijod(f), "a i ir im ið")
			case strings.HasSuffix(h, "inn"),
				strings.HasSuffix(h, "dr"),
				strings.HasSuffix(h, "ðr"),
				strings.HasSuffix(h, "tr"):
				kjenne(h)
			case strings.HasSuffix(h, "a"):
				f := strings.TrimSuffix(h, "a")
				legg(f, endFortid)
				legg(ijod(f), "a i ir im ið")
			default:
				legg(h, " r t i ir")
				legg(strings.TrimSuffix(h, "i"), " ir i r")
			}
		}
	}
	return ut
}

// fasteFormer er dei formene ingen regel gjev: pronomen og dei
// uregelbundne verbi. Bokstaven er slaget (v, n, a; p er alt anna), og
// ordet fyre kolon er slik Zoëga skriv det.
const fasteFormer = `
p ek: mik mér mín mek
p vit: okkr okkar
p vær: vér oss vár
p þú: þik þér þín þek
p þér: yðr yðar
p hann: honum hánum hans
p hón: hana henni hennar hon
p sá: sú þat þann þá þeim þess þeirar þeiri þeirrar þeirri þau þeira
p sá: þeirra þær því þeims
p þeir: þá þeim þeira þeirra þær þau
p sjá: þenna þetta þessum þessi þessir þessar þessa þessu
p hverr: hvern hverjum hverja hverjar hverir hvers hvert hver hverju
p hvárr: hvárt hvárum hvárir hvárs hvárn
p hvat: hví hveim
p engi: engu enginn engan engum engar engir ekki enskis einskis øngu øngum enga
p sik: sér sín sek
p minn: mitt mín míns mínum mína mínir mínar mínu
p þinn: þitt þín þíns þínum þína þínir þínar þínu
p sinn: sitt sín síns sínum sína sínir sínar sínu
p annarr: annan annat aðrir aðrar aðra öðrum annars önnur annarra
a báðir: bæði báðum báða beggja báðar
p tveir: tvau tvær tvá tveim tveggja
p þrír: þrjú þrjár þrjá þrim þriggja
v vera: em ert er erum eruð eru es var vas vart váru várum sé sér séi
v vera: séim væri værir vesa verit verið
v munu: mun man munt mant munum mundi myndi mundu myndu
v skulu: skal skalt skulum skuli skyli skyldi skyldu skulut
v vilja: vill vil vilt vildi vildu vili viljum
v koma: kömr kemr kom komu kvámu kæmi kömk
v eiga: á átt eigu átti áttu eigi ætti
n kné: knjám knjá
n maðr: manni mann manns menn mönnum manna mannz
n faðir: föður feðr feðrum
n bróðir: bróður bræðr
a góðr: gott betri betra beztr bazt baztr betr bezt beztu
a illr: verri verra verstr verst
a mikill: mikit miklu mikla miklum meiri meira mestr mest mesta
a lítill: lítit litlu litlum lítla minni minna minnstr minnst
a margr: mart mörg margt fleiri fleira flestr flest flestir
a gamall: gömlum gamla gamlir ellri ellztr
p aldri: aldregi aldrigi
p fyrir: fyr
p þrysvar: þrisvar
p eðr: eða
a annarr: annan annat aðrir aðrar aðra öðrum annars önnur
n fjöld: fjölð
p inn: it ina inum ins in inir inar inna
p hinn: it ina inum ins in hitt
`

// fastNykel skil like ord aat: «p sá» er pronomenet, «v sá» er «aa
// saa».
func fastNykel(z zoegaOrd) string {
	o := jamnNorroent(z.Ord)
	switch z.Slag {
	case "m.", "f.", "n.":
		return "n " + o
	case "v.":
		return "v " + o
	case "a.":
		return "a " + o
	}
	return "p " + o
}

func (z zoegaOrd) berreVising() bool {
	return len(z.Tydingar) == 0 && z.Visar != ""
}

// kannHeita segjer um h kann vera ei hovudform av ordet. Parentesen
// ber òg preposisjonar og tilvisingar; ei bøygd form byrjar likt med
// ordet, eller misser ein v (verða, urðu).
func (z zoegaOrd) kannHeita(h string) bool {
	switch z.Slag {
	case "m.", "f.", "n.", "a.", "v.":
	default:
		return false
	}
	r, o := []rune(h), []rune(jamnNorroent(z.Ord))
	if h == "að" || len(r) < 2 || len(o) == 0 ||
		len(r) < 3 && z.Slag != "v." {
		return false
	}
	ljod := func(c rune) bool {
		return strings.ContainsRune("aáeéiíoóuúyýæö", c)
	}
	return r[0] == o[0] || ljod(r[0]) && (ljod(o[0]) || o[0] == 'v')
}

func (b *zoegaBok) registrer() {
	legg := func(f string, i, rang int) {
		if f == "" {
			return
		}
		for _, t := range b.form[f] {
			if t.ord == int32(i) && int(t.rang) <= rang {
				return
			}
		}
		b.form[f] = append(b.form[f], zoegaTreff{int32(i), uint8(rang)})
	}
	fast := map[string][]string{}
	for _, l := range strings.Split(fasteFormer, "\n") {
		if o, f, ok := strings.Cut(l, ":"); ok {
			slag, o, _ := strings.Cut(o, " ")
			o = slag + " " + jamnNorroent(o)
			fast[o] = append(fast[o], strings.Fields(f)...)
		}
	}
	// etter: uppslagsordet -> artiklane, for tilvisingane.
	etter := map[string][]int{}
	for i, z := range b.ord {
		if !z.berreVising() {
			o := jamnNorroent(z.Ord)
			etter[o] = append(etter[o], i)
		}
	}
	for i, z := range b.ord {
		lemma := jamnNorroent(z.Ord)
		// «er, sjaa vera»: gjev artikkelen det vert vist til.
		if maal := etter[jamnNorroent(z.Visar)]; z.berreVising() &&
			len(maal) > 0 {
			for _, m := range maal {
				if z.Slag == "" || z.Slag == b.ord[m].Slag ||
					len(maal) == 1 {
					legg(lemma, m, rangFast)
				}
			}
			continue
		}
		// «van-» er ei fyrefesting og kjem etter dei heile ordi.
		if strings.HasSuffix(z.Ord, "-") {
			legg(lemma, i, rangLaus)
			continue
		}
		legg(lemma, i, rangOrd)
		for _, m := range z.Medord {
			legg(jamnNorroent(m), i, rangFast)
		}
		for _, f := range fast[fastNykel(z)] {
			legg(jamnNorroent(f), i, rangFast)
		}
		for _, h := range z.Hovud {
			if h = jamnNorroent(h); z.kannHeita(h) {
				legg(h, i, rangHovud)
			}
		}
		rang := rangRekna
		if z.Slag == "v." && len(z.Hovud) == 0 {
			rang = rangLaus
		}
		for _, f := range z.former() {
			if len([]rune(f)) > 1 {
				legg(f, i, rang)
			}
		}
	}
}

// Det som kann henga paa eit ord: middelforma (-sk), bunden form,
// nektingi (-at), «ek» (-k) og «þú» (-ðu).
var hengande = []struct {
	av  string
	paa []string
}{
	{"umk", []string{"a", "um"}},
	{"sk", []string{"", "r"}}, {"st", []string{"", "r"}},
	{"zk", []string{"", "t", "ð"}}, {"zt", []string{"", "t", "ð"}},
	{"inum", []string{"", "i"}}, {"inn", []string{""}},
	{"ins", []string{""}}, {"ina", []string{""}},
	{"inni", []string{""}}, {"innar", []string{""}},
	{"num", []string{"", "m"}}, {"nir", []string{""}},
	{"nar", []string{""}}, {"nna", []string{""}},
	{"in", []string{""}}, {"it", []string{""}},
	{"na", []string{""}}, {"at", []string{""}},
	{"ðu", []string{"", "ð"}}, {"du", []string{""}},
	{"tu", []string{""}}, {"a", []string{""}}, {"t", []string{""}},
	{"k", []string{"", "a"}}, {"s", []string{""}},
}

// treff leitar fyrst etter ordet, so etter ordet med ó- skrive ú-
// (Zoëga skriv úvinr), og so etter ordet utan det som heng paa.
func (b *zoegaBok) treff(ord string) []zoegaTreff {
	o := jamnNorroent(ord)
	skrift := []string{o}
	if r, ok := strings.CutPrefix(o, "ó"); ok {
		skrift = append(skrift, "ú"+r)
	}
	for _, s := range skrift {
		if t := b.form[s]; len(t) > 0 {
			return append([]zoegaTreff(nil), t...)
		}
	}
	for _, h := range hengande {
		for _, s := range skrift {
			st, ok := strings.CutSuffix(s, h.av)
			if !ok || len([]rune(st)) < 2 {
				continue
			}
			var ut []zoegaTreff
			for _, p := range h.paa {
				for _, t := range b.form[st+p] {
					ut = append(ut, zoegaTreff{t.ord,
						uint8(rangHeng) + t.rang})
				}
			}
			if len(ut) > 0 {
				return ut
			}
		}
	}
	return nil
}
