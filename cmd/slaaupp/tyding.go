package main

import "strings"

// Tyding er ei einskild tyding med alt som høyrer henne til.
//
// Fyrr laag tydingarne og dømi i kvar si liste paa uppslaget, og daa var
// det ikkje raad aa vita kva døme som høyrde til kva tyding. Ordbøkerne
// *gjev* oss bandet — ordbokapi held Content og Examples i hop i same
// eska, og NAOB skil tydingarne i kvar si — men me klipte det yver i
// lesingi. Difor eig tydingi no dømi sine sjølv.
type Tyding struct {
	// Nr er nummeret ordboki gjev tydingi: «1», «2a». Tomt naar ordboki
	// ikkje nummererer.
	Nr string `json:"nr,omitempty"`
	// Merke er dei innleiande merkelappane: «overført», «nedsetjande».
	// Dei er stutte og stend or ei stengd liste — fagfelt og bruksmaate.
	Merke []string `json:"merke,omitempty"`
	// Kvalifikator er ei innskrenking skrivi ut i full setning: «mest um
	// eldre tilhøve», «i samband med adjektiv», «brukt som adverb».
	//
	// Han er ikkje eit merke og ikkje ein del av tydingi. Eit merke er
	// ein lapp or ei stengd liste; ein kvalifikator er fri prosa som
	// segjer *naar* tydingi gjeld. Blandar ein deim, fær ein anten ei
	// tyding som byrjar midt i ei innskrenking, eller ein merkelapp paa
	// tjuge ord. Difor stend han for seg — og i visingi er han bandet
	// yver kortet, ikkje fyrste ordi i tydingi.
	Kvalifikator []string `json:"kvalifikator,omitempty"`
	// Tekst er sjølve tydingi, utan merke og utan tilvising.
	Tekst string `json:"tekst"`
	// Bitar er tydingi slik ordboki skreiv henne, stykke for stykke.
	//
	// Ordbokene skriv ikkje éi setning men fleire, og skiljet millom
	// deim er ikkje pynt: «samanhefta eller innbundne ark med tekst» og
	// «som etterledd i ord som barnebok, ordbok» er tvo ulike ting um
	// same ordet. Fyrr limte me deim i hop med eit mellomrom, og daa
	// stod det «… bilete på som etterledd i ord som barnebok», som ikkje
	// er ei setning i det heile. Fyrste biten er det ordet tyder; dei
	// hine er korleis det vert nytta.
	Bitar []string `json:"bitar,omitempty"`
	// Jamfor er den delen som peikar burt paa andre ord.
	Jamfor string `json:"jamfor,omitempty"`
	// Doeme er hennar eigne bruksdøme, ikkje ei felles liste.
	Doeme []string `json:"doeme,omitempty"`
	// Sitat er dømi med kjelda paa: forfattar, verk og aar.
	Sitat []Sitat `json:"sitat,omitempty"`
	// Homograf er kva artikkel tydingi kom or. Ho fylgjer med so ho ikkje
	// kann hamna under feil uppslagsord naar kolonnorne vert fletta.
	Homograf int `json:"homograf,omitempty"`
	// Kjelde er kven som sa det.
	Kjelde string `json:"kjelde,omitempty"`
	// Uankra segjer at me ikkje veit kva artikkel tydingi høyrer til.
	//
	// DanNet gjev tydingar utan homografnummer. Skreiv me deim inn under
	// kvar artikkel, kom «lille, trekantet frugt fra træer af slægten
	// bøg» til aa standa under bog1 (boki) like so vel som under bog2
	// (bøkenoti) — og daa lyg tabellen. Ei uankra tyding høyrer til
	// *lemmaet*, og skal segja frå um det.
	Uankra bool `json:"uankra,omitempty"`
}

// full er tydingi slik ho skal lesast i ei linja: merke, tekst, tilvising.
func (t Tyding) full() string {
	var d []string
	if len(t.Merke) > 0 {
		d = append(d, "("+strings.Join(t.Merke, ", ")+")")
	}
	if t.Tekst != "" {
		d = append(d, t.Tekst)
	}
	if t.Jamfor != "" {
		d = append(d, t.Jamfor)
	}
	return strings.Join(d, " ")
}

func (t Tyding) tom() bool {
	return t.Tekst == "" && t.Jamfor == "" && len(t.Doeme) == 0 && len(t.Sitat) == 0
}

// nyTyding deler ei raa tydingslina i merke, tekst og tilvising, og bind
// dømi til henne.
func nyTyding(raa string, doeme ...string) Tyding {
	b := reinsTyding(raa)
	t := Tyding{Merke: b.Merke, Kvalifikator: b.Kvalifikator, Tekst: b.Tekst, Jamfor: b.Jamfor}
	for _, d := range doeme {
		t.leggDoeme(d)
	}
	return t
}

func (t *Tyding) leggDoeme(d string) {
	if d = strings.TrimSpace(d); d != "" && !finst(t.Doeme, d) {
		t.Doeme = append(t.Doeme, d)
	}
}

// finnTyding leitar upp ei tyding med same teksti, so ei kjelda som gjev
// same tydingi tvo gonger ikkje lagar tvo rader.
func finnTyding(alle []Tyding, tekst string) int {
	tekst = strings.TrimSpace(tekst)
	for i, t := range alle {
		if strings.EqualFold(t.Tekst, tekst) {
			return i
		}
	}
	return -1
}
