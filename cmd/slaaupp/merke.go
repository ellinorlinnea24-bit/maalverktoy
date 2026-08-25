package main

import "strings"

// Merki i denne fili er *utleidde*, ikkje valde.
//
// Eit teikn ein hev funne paa lyt lærast utanaat, og daa er det ei
// forkorting med ein annan bunad. Difor kjem kvart merke her anten fraa
// eit teiknsett som alt er innarbeidt (kjønsteikni) eller beint or
// bøygningi sjølv (sjølvljodparet).
//
// Tri kanalar paa kvart merke — teikn, bokstav og farge — so kvar av dei
// kann falla burt utan at merket vert stumt. Ein av tjuge menn skil ikkje
// raudt fraa grønt.

// ---- kjøn ----
//
// Mars og Venus er dei innarbeidde teikni for han- og hokjøn, bruka i
// grasleiken og i ordbøker sidan Linné. Inkjekjønet hev sitt eige (⚲),
// og samkjønet — som er han *og* ho, ikkje eit tridje kjøn — hev teiknet
// som er baade (⚥). Ingen ting er funne paa her.

// kjoensteikn gjev det innarbeidde teiknet for eit kjøn.
var kjoensteikn = map[string]string{
	"hankjøn":   "♂", // ♂ Mars
	"hokjøn":    "♀", // ♀ Venus
	"inkjekjøn": "⚲", // ⚲ nøytrum
	"samkjøn":   "⚥", // ⚥ han og ho
}

// ---- bøygningsklassa ----

// Sjølvljodpar er dei tvo sjølvljodarne endingarne køyra paa: den i den
// bundne eintalsendingi, og den i fleirtalsendingi.
//
// Aasen, Norsk Grammatik §§156-157 og §178:
//
//	hankjøn        -en   -ar     e · a
//	hokjøn sterk   -i    -er/-ar i · e
//	hokjøn linn    -a    -or     a · o
//	inkjekjøn      -et   — / -i  e · i
//
// Fire par, ingen tvo like. Heile skipnaden køyrer paa fire sjølvljodar,
// og dei fire er *endingarne sjølve* — ikkje eit teikn som stend for
// deim. Det er inkje aa tyda.
//
// Merk at paret ikkje vert slege upp i eit fast bord. Det vert lese ut or
// formerne uppslaget verkeleg hev, so ei ordbok som ikkje segjer kjønet
// like vel fær klassa si.
type Sjolvljodpar struct {
	Eintal   string `json:"eintal,omitempty"`   // sjølvljoden i b. eintal
	Fleirtal string `json:"fleirtal,omitempty"` // sjølvljoden i fleirtal
	// Ending er endingarne sjølve, til aa skriva ut: «-en · -ar».
	EintalEnding   string `json:"eintal_ending,omitempty"`
	FleirtalEnding string `json:"fleirtal_ending,omitempty"`
	// Bunde fleirtal er ikkje ein del av Aasens firdeling — han skil paa
	// dei tvo yver — men lesaren leitar etter det, og eit mynster som
	// endar midt i bøygningi ser ut som eit hol.
	//
	// Det stend som ending naar stomnen staar: «hatt, hattane» → -ane.
	// Det er inga rekning — endingi er det som stend att naar det ordet
	// *ordboki sjølv* gav som grunnform er teki av framanfraa.
	//
	// Held ikkje stomnen, stend heile ordet: «bok, bøkene» hev korkje
	// «bok» eller «bøker» i seg utan at noko brotnar, og ei ending me
	// hadde skore ut med kniven, hadde vori vaar og ikkje ordboki si.
	// Det er nettupp der ordet er ulikt seg sjølv at lesaren treng aa
	// sjaa det heilt.
	BundeFleirtalEnding string `json:"bunde_fleirtal_ending,omitempty"`
	BundeFleirtal       string `json:"bunde_fleirtal,omitempty"`
}

// Ljodslot er éi ending med sjølvljoden sin peika ut.
//
// «i·e» framfyre «-i · -er» sa ingen ting um kva i-en og e-en var. Dei
// *er* sjølvljodarne i endingarne, og daa skal dei stande i deim og
// ikkje ved sida av deim.
type Ljodslot struct {
	Namn    string `json:"namn"`              // «bunde eintal»
	Stutt   string `json:"stutt"`             // «eint. bu.»
	Fyre    string `json:"fyre"`              // det som stend fyre sjølvljoden
	Ljod    string `json:"ljod"`              // sjølvljoden som ber mynsteret
	Etter   string `json:"etter"`             // resten
	Berande bool   `json:"berande,omitempty"` // er han ein av Aasens tvo?
	// Heil segjer at slotten ber ei heil form og ikkje ei ending.
	Heil bool `json:"heil,omitempty"`
}

// Slott gjev endingarne med sjølvljoden merkt av.
func (s Sjolvljodpar) Slott() []Ljodslot {
	del := func(namn, stutt, ending, ljod string, berande bool) (Ljodslot, bool) {
		if ending == "" {
			return Ljodslot{}, false
		}
		l := Ljodslot{Namn: namn, Stutt: stutt, Etter: ending, Berande: berande}
		if ljod != "" {
			if i := strings.Index(ending, ljod); i >= 0 {
				l.Fyre, l.Ljod, l.Etter = ending[:i], ljod, ending[i+len(ljod):]
			}
		}
		return l, true
	}
	var ut []Ljodslot
	if l, ja := del("bunde eintal", "eint. bu.", s.EintalEnding, s.Eintal, true); ja {
		ut = append(ut, l)
	}
	if l, ja := del("ubunde fleirtal", "fl. ub.", s.FleirtalEnding, s.Fleirtal, true); ja {
		ut = append(ut, l)
	}
	if s.BundeFleirtalEnding != "" {
		ut = append(ut, Ljodslot{
			Namn: "bunde fleirtal", Stutt: "fl. bu.",
			Etter: s.BundeFleirtalEnding,
		})
	} else if s.BundeFleirtal != "" {
		ut = append(ut, Ljodslot{
			Namn:  "bunde fleirtal — ordet skifter stomn",
			Stutt: "fl. bu.", Etter: s.BundeFleirtal, Heil: true,
		})
	}
	return ut
}

func (s Sjolvljodpar) Tom() bool { return s.Eintal == "" && s.Fleirtal == "" }

// Par er merket slik det skal lesast: «e·a».
func (s Sjolvljodpar) Par() string {
	if s.Tom() {
		return ""
	}
	if s.Fleirtal == "" {
		return s.Eintal
	}
	if s.Eintal == "" {
		return "·" + s.Fleirtal
	}
	return s.Eintal + "·" + s.Fleirtal
}

// Endingar er endingarne skrivne ut: «-en · -ar».
func (s Sjolvljodpar) Endingar() string {
	var d []string
	if s.EintalEnding != "" {
		d = append(d, "-"+s.EintalEnding)
	}
	if s.FleirtalEnding != "" {
		d = append(d, "-"+s.FleirtalEnding)
	}
	return strings.Join(d, " · ")
}

// sjolvljodar er dei fire endingarne køyra paa. Ein ljod som ikkje er her
// er ikkje ein endingsvokal, og skal ikkje faa farge.
var sjolvljodar = "aeio"

// sisteSjolvljod gjev den siste sjølvljoden i ein streng.
func sisteSjolvljod(s string) string {
	r := []rune(strings.ToLower(s))
	for i := len(r) - 1; i >= 0; i-- {
		if strings.ContainsRune(sjolvljodar, r[i]) {
			return string(r[i])
		}
	}
	return ""
}

// fyrsteSjolvljod gjev den fyrste sjølvljoden i ein streng. Ei ending
// vert lesi framanfraa: «-ar» er a, ikkje r; «-en» er e.
func fyrsteSjolvljod(s string) string {
	for _, c := range strings.ToLower(s) {
		if strings.ContainsRune(sjolvljodar, c) {
			return string(c)
		}
	}
	return ""
}

// Endingarne er ei *stengd* mengd. Det er heile poenget med merket: eit
// maal med fire endingsvokalar hev ikkje uendeleg mange endingar, og daa
// kann ein kjenna att endingi i staden for aa rekna henne ut.
//
// Aasen §§156-157 (bunde eintal), §178 (fleirtal). Lengste treff vinn, so
// «-arne» ikkje vert lese som «-ne».
var (
	endingarEintBu  = []string{"et", "at", "en", "in", "an", "i", "a", "t", "n"}
	endingarFleirUb = []string{"ar", "er", "or", "ir", "ur", "r", "e"}
	endingarFleirBu = []string{"arne", "erne", "orna", "erna", "arna", "ane",
		"ene", "ne", "na", "i", "o"}
)

// endingAv kjenner att endingi i ei bøygd form.
//
// Fyrst prøver me den stengde lista: hev formi ei kjend ending, og det
// som stend fyre henne minner um grunnformi, er det henne. Det taaler
// umljod — «bok» og «bøker» hev ikkje same stomnen, men «-er» er like
// fullt endingi, og ei rein prefiksjamføring vilde ha svara «øker».
//
// Fyrst naar ingi kjend ending passar, fell me attende paa aa taka det
// som stend att naar grunnformi er skreidd av framanfraa.
func endingAv(grunn, boygd string, kjende []string) string {
	g, b := strings.ToLower(grunn), strings.ToLower(boygd)
	if b == "" {
		return ""
	}
	// Stomnen er grunnformi utan utljodsvokalen: «Vise» hev stomnen
	// «vis-», og daa er «visen» ikkje «-n» men «-en», som er den
	// endingi Aasen fører upp.
	stomn := g
	if n := len([]rune(stomn)); n > 1 && strings.ContainsRune("ae", []rune(stomn)[n-1]) {
		stomn = string([]rune(stomn)[:n-1])
	}
	for _, e := range kjende {
		if !strings.HasSuffix(b, e) || len(b) <= len(e) {
			continue
		}
		fyre := b[:len(b)-len(e)]
		// Det som stend fyre endingi lyt vera stomnen, eller minna nok
		// um han til at umljod kann forklara skilnaden.
		if fyre == stomn || fyre == g || sameLengd(fyre, stomn) {
			return e
		}
	}
	if e := prefiksEnding(g, b); e != "" {
		return e
	}
	return prefiksEnding(stomn, b)
}

// sameLengd segjer um tvo stomnar er like lange og skil seg i høgst ein
// bokstav. Det er umljod: bok/bøk, bond/bønd, natt/nett.
func sameLengd(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) != len(rb) || len(ra) == 0 {
		return false
	}
	ulike := 0
	for i := range ra {
		if ra[i] != rb[i] {
			ulike++
		}
	}
	return ulike == 1
}

// prefiksEnding gjev det som stend att av bøygdformi naar grunnformi er
// skreidd av framanfraa. «Sol» + «Soli» gjev «i».
func prefiksEnding(grunn, boygd string) string {
	g, b := []rune(strings.ToLower(grunn)), []rune(strings.ToLower(boygd))
	i := 0
	for i < len(g) && i < len(b) && g[i] == b[i] {
		i++
	}
	if i == 0 || i >= len(b) {
		return ""
	}
	return utanBindestrek(string(b[i:]))
}

// utanBindestrek tek burt bindestreken framfyre ei ending.
//
// Bokstavord vert skrivne med bindestrek fyre endingi — ordboki fører
// «f-en, f-ar, f-ane», og det er rett skrivemaate. Men streken er ein
// skøyt millom bokstaven og endingi, ikkje ein del av endingi sjølv.
// Vart han standande, fekk slotten endingi «-en», og malen — som set
// sin eigen strek framfyre kvar ending — skreiv «--en».
//
// Baade den vanlege og den harde bindestreken, og den tynne streken
// ordbøkerne stundom nytta.
func utanBindestrek(e string) string {
	return strings.TrimLeft(e, "-\u2010\u2011\u2012\u2013")
}

// sjolvljodparAv les klassa ut or formerne uppslaget hev.
//
// Fyrst den bundne eintalsendingi. Er ho tom — hokjøn linn hev same formi
// bundi som ubundi, «Visa/Visa» — tek me den siste sjølvljoden i formi
// sjølv, som er nett den endingi.
//
// So fleirtalet. Inkjekjønet hev inkje ubunde fleirtalsmerke i det heile
// («Hus/Hus»), og det tome romet er sjølve merket; daa tek me den bundne
// («Husi»).
func sjolvljodparAv(u *Uppslag) Sjolvljodpar {
	var s Sjolvljodpar
	grunn := fyrsteForm(u, eintUb)
	if grunn == "" {
		grunn = u.Lemma
	}

	if bu := fyrsteForm(u, eintBu); bu != "" {
		e := endingAv(grunn, bu, endingarEintBu)
		if e == "" {
			// Bundi og ubundi er like — hokjøn linn, «Visa/Visa» — og
			// daa *er* utljoden endingi.
			e = sisteSjolvljod(bu)
		}
		s.Eintal, s.EintalEnding = fyrsteSjolvljod(e), e
	}

	if fleir := fyrsteForm(u, fleirUb); fleir != "" {
		if e := endingAv(grunn, fleir, endingarFleirUb); e != "" {
			s.Fleirtal, s.FleirtalEnding = fyrsteSjolvljod(e), e
		}
	}
	if bf := fyrsteForm(u, fleirBu); bf != "" {
		// Staar stomnen, er endingi det som stend att naar han er teki
		// av framanfraa — «hatt, hattane» → -ane. Skifter han, stend
		// heile ordet: «bøkene» byrjar ikkje paa «bok», og daa finst det
		// ingi ending aa taka utan aa skjera i ordet sjølv.
		if e, ja := endingEtter(grunn, bf); ja {
			s.BundeFleirtalEnding = e
		} else {
			s.BundeFleirtal = bf
		}
		// Inkjekjønet hev inkje ubunde fleirtalsmerke i det heile
		// («Hus/Hus»), og det tome romet er sjølve merket. Daa ber den
		// bundne formi klassa: «Husi».
		//
		// Berre inkjekjønet. Hjaa hokjønet er eit tomt fleirtalsrom ikkje
		// eit merke men eit hol i spalta — Aasen fører «Skrifti» og ikkje
		// fleirtalet — og daa stod den bundne formi i den ubundne si
		// plass: «-i, -i». Veit me ikkje kjønet, gjeng me som fyrr.
		kj := normkjoen(u.Kjoen)
		if s.Fleirtal == "" && (kj == "" || kj == "inkjekjøn") {
			if e := endingAv(grunn, bf, endingarFleirBu); e != "" {
				s.Fleirtal, s.FleirtalEnding = fyrsteSjolvljod(e), e
			}
		}
	}
	return s
}

// endingEtter gjev det som stend att av formi naar stomnen er teki av
// framanfraa, og segjer fraa um han i det heile stend der.
//
// Dette er ei prøva og ikkje ei rekning: anten byrjar den bundne formi
// paa det ordet ordboki gav som grunnform, eller so gjer ho det ikkje.
// «hattane» byrjar paa «hatt»; «bøkene» byrjar ikkje paa «bok».
func endingEtter(grunn, form string) (string, bool) {
	g, f := strings.ToLower(grunn), strings.ToLower(form)
	if g == "" || len(f) <= len(g) || !strings.HasPrefix(f, g) {
		return "", false
	}
	rest := utanBindestrek(form[len(grunn):])
	if rest == "" {
		return "", false
	}
	return rest, true
}

// fyrsteForm gjev den fyrste formi i ein slot, eller tomt.
func fyrsteForm(u *Uppslag, s slot) string {
	if v := u.Former[s]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// normLjodpar gjev klassa etter norma, naar formerne ikkje kann gjeva
// henne.
//
// Aasen fører ingi namnordsparadigme i ordboki — han gjev kjønet og let
// grammatikken gjera resten. Slaar ein upp «sol», er difor den einaste
// bundne eintalsformi paa bordet ordbanken sitt statsnynorske «sola», og
// merket vilde ha svara a·e der norma segjer i·e. Det er nett den
// skilnaden verktøyet er til for aa syna.
//
// Reglarne er Aasens eigne, §§156-157 og §178. Hokjønet er linnt naar
// lemmaet endar paa -a (§169) og sterkt elles; det er det einaste kjønet
// der endingi sjølv skil sterk fraa linn.
func normLjodpar(kjoen, lemma string) Sjolvljodpar {
	par := func(e, f string) Sjolvljodpar {
		return Sjolvljodpar{
			Eintal: fyrsteSjolvljod(e), EintalEnding: e,
			Fleirtal: fyrsteSjolvljod(f), FleirtalEnding: f,
		}
	}
	switch normkjoen(kjoen) {
	case "hankjøn":
		return par("en", "ar")
	case "hokjøn":
		// §169: dei linne hokjønsordi er dei som enda paa -a. Dei
		// moderne ordbøkerne skriva same ordi med -e — «klokke» for
		// Klokka, «vise» for Visa — so utljoden -e tel med her.
		// (I inkjekjøn gjer han det ikkje: §156 fører «Eple» inn under
		// den sterke bøygningi.)
		if u := strings.ToLower(lemma); strings.HasSuffix(u, "a") || strings.HasSuffix(u, "e") {
			return par("a", "or") // linn: Visa, Visor
		}
		return par("i", "er") // sterk: Soli, Bøker
	case "inkjekjøn":
		// Inkjekjønet hev inkje ubunde fleirtalsmerke; det er den bundne
		// formi som ber klassa: Hus, Huset, Hus, Husi.
		return par("et", "i")
	}
	return Sjolvljodpar{}
}

// ---- tonelag ----
//
// I hankjøn og inkjekjøn skil sterk og linn bøygjing seg *berre* i
// tonelaget — Aasen §157: «I Hankjønsordene faar den svage Bøining samme
// Endelse som den stærke og fraskiller sig kun i Betoningen (Dom-en,
// Tim-en)»; og §156 um inkjekjønet: «kun adskilles ved Betoningen (Hus-et,
// Eple-t)». I hokjøn skil dei seg i endingi (Sol-i, Klokka), og daa ber
// bokstaven det.
//
// Difor stend tonemerket berre der det verkeleg skil noko. Ei fylling
// eller ein farge til vilde ha logi um hankjønet.

// Tonemerke er teiknet for eit tonelag.
type Tonemerke struct {
	Lag   int    `json:"lag"`   // 1 eller 2
	Teikn string `json:"teikn"` // ¹ eller ²
	Namn  string `json:"namn"`  // «stødtone» / «lett tonelag»
}

var (
	tonelag1 = Tonemerke{1, "¹", "stødtone"}
	tonelag2 = Tonemerke{2, "²", "lett tonelag"}
)

// tonelagSkil segjer um tonelaget er det einaste som skil sterk fraa linn
// i denne ordklassa og dette kjønet.
func tonelagSkil(kjoen string) bool {
	k := normkjoen(kjoen)
	return k == "hankjøn" || k == "inkjekjøn"
}

// tonelagAv gjev tonelaget ut fraa grunnformi.
//
// Aasen §67: det sterke tonelaget gjeld naar endingi er lagd til eit
// einstavingsord — Dalen, Dagen, Landet — og det lette gjeld elles:
// Enden, Timen, Stykket. Stavingstalet i grunnformi er difor svaret.
func tonelagAv(grunn string) (Tonemerke, bool) {
	n := stavingar(grunn)
	switch {
	case n == 1:
		return tonelag1, true
	case n > 1:
		return tonelag2, true
	}
	return Tonemerke{}, false
}

// stavingar tel stavingarne grovt: kvar samling sjølvljodar er ei.
func stavingar(s string) int {
	n, inne := 0, false
	for _, c := range strings.ToLower(s) {
		vokal := strings.ContainsRune("aeiouyæøå", c)
		if vokal && !inne {
			n++
		}
		inne = vokal
	}
	return n
}
