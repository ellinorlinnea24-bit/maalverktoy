package main

// Det som stend ikring teksten. Ei bok ligg open: hyrno er vegen heim og
// korti, namnet øvst paa sida slepper innhaldslista ned, og nedst stend
// kor langt ein er komen. Grammatikken hev reiskap ein lyt hava for
// handi, so der er det ei stong med bokryggen midt paa
// (malar/topp.html, plass.js).

import "strings"

type toppdata struct {
	Bok      *hyllebok
	Del      int // indeks i Bok.Delar; -1 paa tittelbladet
	Stad     *lesestad
	Forfalne int
	Oob      bool        // htmx byter ut ryggen for seg
	Reiskap  string      // siste § i Grammatikken, som hev stonga
	Kjelde   string      // ein artikkel syner kvar han kjem ifraa
	Lang     string      // maalet i namnet paa artikkelen
	Cover    bool        // sida med umslaget, fyre fyrste delen
	Home     []*hyllebok // homeSpines; i Grammatikken ingi
}

// topp er stonga paa ei side i boki id.
func (b *Bibliotek) topp(id string, del int) toppdata {
	return toppdata{Bok: b.anyBook(id), Del: del,
		Stad: b.plass.hent(id), Forfalne: b.kort.forfalne(),
		Home: b.homeSpines()}
}

// Topp er stonga i Grammatikken. Sidone der er dei same for alle
// lesarar, so ho veit korkje um kort eller bokmerke.
func (d sidedata) Topp() toppdata {
	return toppdata{Bok: d.Verk.Bok, Del: d.Aktiv.Id, Oob: d.Oob,
		Reiskap: d.Verk.SisteP}
}

// Merkt: eit merkeband ligg i boki naar ein er inne i henne.
func (t toppdata) Merkt() bool { return t.Del >= 0 || t.Stad != nil }

// Innhald: namnet er ein knapp. Paa tittelbladet stend lista alt paa
// sida, og ein artikkel hev ingi.
func (t toppdata) Innhald() bool {
	return (t.Del >= 0 || t.Cover) && t.Kjelde == ""
}

// brote er ein tekst med det siste ordet for seg, so pili etter det
// aldri vert ståande aaleine paa ei line.
type brote struct{ Fyre, Siste string }

func brjot(s string) brote {
	i := strings.LastIndexByte(s, ' ') + 1
	return brote{s[:i], s[i:]}
}

// Namn er det som stend fremst paa ryggen, stytt som paa hylla.
func (t toppdata) Namn() brote {
	if t.Kjelde != "" {
		return brjot(t.Kjelde)
	}
	return brjot(ryggtittel(t.Bok.Rund()))
}

// Delnamn er delen ein er i. Heiter han det same som boki, vert det
// ikkje sagt tvo gonger.
func (t toppdata) Delnamn() brote {
	if t.Cover {
		return brote{Siste: "Omslag"}
	}
	if t.Del < 0 || t.Del >= len(t.Bok.Delar) {
		return brote{}
	}
	n := t.Bok.Delar[t.Del].Namn
	if n == t.Bok.Rund() && t.Kjelde == "" {
		return brote{}
	}
	return brjot(n)
}

// ordFyre er talet paa ord fyre del i.
func (bk *hyllebok) ordFyre(i int) (n int) {
	for _, d := range bk.Delar[:i] {
		n += d.Ord
	}
	return n
}

// Fyre og DelOrd er det plass.js treng til aa rekna prosenten medan ein
// rullar.
func (t toppdata) Fyre() int { return t.Bok.ordFyre(max(0, t.Del)) }

func (t toppdata) DelOrd() int {
	if t.Del < 0 {
		return 0
	}
	return t.Bok.Delar[t.Del].Ord
}

// Prosent er kor langt ein er komen: til bokmerket paa tittelbladet, og
// til byrjingi av delen elles, til plass.js hev maalt.
func (t toppdata) Prosent() int {
	if t.Del < 0 {
		return t.Bok.Prosent(t.Stad)
	}
	return t.Bok.Prosent(&lesestad{Del: t.Del})
}

// Syner: paa tittelbladet stend det ingen prosent fyrr ein hev byrja.
func (t toppdata) Syner() bool { return t.Del >= 0 || t.Stad != nil }

const (
	faaDelar  = 8   // so faa delar er store kvar for seg
	minstHakk = 1.5 // prosent millom tvo hakk, og ut til endane
)

// Hakk er kvar dei store delane byrjar, i prosent: bolkane i boki, eller
// aktene naar det er faa av deim. Elles er framgangslina heil.
func (t toppdata) Hakk() (ut []float64) {
	delar, alt := t.Bok.Delar, float64(t.Bok.Ord)
	if alt == 0 {
		return nil
	}
	sist, iBolk := 0.0, false
	for i, d := range delar {
		stor := len(delar) <= faaDelar ||
			iBolk && d.Bolk != delar[i-1].Bolk
		iBolk = iBolk || d.Bolk != ""
		p := 100 * float64(t.Bok.ordFyre(i)) / alt
		if stor && p-sist >= minstHakk && 100-p >= minstHakk {
			ut = append(ut, p)
			sist = p
		}
	}
	return ut
}

// toppbit er ei rad i innhaldslista.
type toppbit struct {
	*bokdel
	No     bool // sida ein er paa
	Her    bool // der ein er komen: sida, eller bokmerket
	Lesen  bool
	Fyrst  bool   // fyrste i bolken sin
	Attaat string // «§ 1–12», og lengdi paa tittelbladet
}

func (t toppdata) Bitar() []toppbit {
	ut := make([]toppbit, len(t.Bok.Delar))
	her := t.Del
	if her < 0 && t.Stad != nil {
		her = t.Stad.Del
	}
	bolk := ""
	for i := range t.Bok.Delar {
		d := &t.Bok.Delar[i]
		ut[i] = toppbit{bokdel: d, No: i == t.Del, Her: i == her,
			Lesen: i < her, Fyrst: d.Bolk != bolk, Attaat: d.Merk}
		if t.Del < 0 && !t.Cover && d.Merk == "" {
			ut[i].Attaat = d.Lengd
		}
		bolk = d.Bolk
	}
	return ut
}

// Mange: ei lang liste vert sett i spaltor.
func (t toppdata) Mange() bool { return len(t.Bok.Delar) > faaDelar }

// Rutor: kapitli heiter berre 1, 2, 3 …, og stend i rutor i staden for
// kvar si line.
func (t toppdata) Rutor() bool {
	for _, d := range t.Bok.Delar {
		if !d.Tal {
			return false
		}
	}
	return true
}
