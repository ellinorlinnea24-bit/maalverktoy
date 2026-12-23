// Package tagger segjer kva ordklassa eit ord helst hev: slik det plar
// vera i maalet, eller slik det stend i ei setning. Tavlone er talde
// upp i Universal Dependencies (tables/LICENSE.md) med train.go.
//
// Han gissar. Difor gjev han alltid heile rekkja, den likaste fyrst, og
// den som spyr, vel millom dei klassone ordbøkene hev.
package tagger

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

//go:embed tables/*.gz
var tavlor embed.FS

// Slag er det tavlone tel. Dei er finare enn ordklassone, av di grannane
// segjer meir daa: etter «vil» kjem ei nemneform, etter «hadde» eit
// partisipp. Klassor segjer kva ordklassa kvart slag høyrer til.
const (
	Namnord = iota
	Eigennamn
	Notid // og fortid, og bodeform
	Nemneform
	Partisipp
	Hjelpeverb
	Kjenneord
	Biord
	Pronomen
	Preposisjon
	Sideordnande
	Underordnande
	Infinitivmerke
	Determinativ
	Talord // determinativ i ordbøkene
	Interjeksjon
	Teikn // alt som ikkje er ord
	mengd // og kanten av setningi
)

var Klassor = [mengd]string{"namnord", "namnord", "gjerningord",
	"gjerningord", "gjerningord", "gjerningord", "kjenneord", "biord",
	"pronomen", "preposisjon", "bindeord", "bindeord", "bindeord",
	"determinativ", "determinativ", "interjeksjon", ""}

type fordeling [mengd]float64

func (f *fordeling) sum() (s float64) {
	for _, x := range f {
		s += x
	}
	return s
}

// Tavla er det ein veit um eitt maal.
type Tavla struct {
	ord  map[string]*fordeling
	hale map[string]*fordeling // dei siste bokstavane i ordet
	slag fordeling             // kor stor del kvart slag er
	// steg[a][b] er kor ofte b kjem etter a.
	steg [mengd + 1][mengd + 1]float64
}

var (
	lyklar sync.Mutex
	lesne  = map[string]*Tavla{}
)

// For gjev tavla for «nn», «nb» eller «da», og nil for andre maal.
func For(maal string) *Tavla {
	if maal != "nn" && maal != "nb" && maal != "da" {
		return nil
	}
	lyklar.Lock()
	defer lyklar.Unlock()
	t, ok := lesne[maal]
	if !ok {
		var err error
		if t, err = les(maal); err != nil {
			panic(err) // tavla er bygd inn; ho kann ikkje vanta
		}
		lesne[maal] = t
	}
	return t
}

// les tek inn ei tavla. Kvar lina er «slag namn tal tal …», med tali i
// same rekkja som slagi og nullone paa slutten burte.
func les(maal string) (*Tavla, error) {
	f, err := tavlor.Open("tables/" + maal + ".gz")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	t := &Tavla{ord: map[string]*fordeling{},
		hale: map[string]*fordeling{}}
	liner := bufio.NewScanner(z)
	for liner.Scan() {
		f := strings.Fields(liner.Text())
		if len(f) < 3 || len(f) > mengd+3 {
			return nil, fmt.Errorf("%s: rar lina %q", maal, f)
		}
		tal := make([]float64, mengd+1)
		for i, s := range f[2:] {
			if tal[i], err = strconv.ParseFloat(s, 64); err != nil {
				return nil, err
			}
		}
		d := fordeling(tal[:mengd])
		switch f[0] {
		case "w":
			t.ord[f[1]] = &d
		case "s":
			t.hale[f[1]] = &d
		case "t":
			n, err := strconv.Atoi(f[1])
			if err != nil || n < 0 || n > mengd {
				return nil, fmt.Errorf("%s: slag %q", maal,
					f[1])
			}
			sum := 0.0
			for _, x := range tal {
				sum += x
			}
			for i, x := range tal {
				t.steg[n][i] = (x + 0.1) / (sum + 0.1*(mengd+1))
			}
			if n < mengd {
				t.slag[n] = sum
			}
		}
	}
	sum := t.slag.sum()
	for i := range t.slag {
		t.slag[i] = (t.slag[i] + 1) / (sum + mengd)
	}
	return t, liner.Err()
}

// finn gjev det tavla veit um ordet, eller um det same ordet i nyare
// skrift: Aasen og Ibsen skreiv «paa».
func (t *Tavla) finn(ord string) *fordeling {
	if d := t.ord[ord]; d != nil {
		return d
	}
	return t.ord[strings.ReplaceAll(ord, "aa", "å")]
}

// lengsteHale er so mange bokstavar av ordenden me ser paa.
const lengsteHale = 4

// likt er kor truleg kvart slag er for ordet aaleine. Eit sjeldsynt
// ord lærer òg av andre ord med same enden.
func (t *Tavla) likt(ord string) fordeling {
	ut := t.slag
	r := []rune(ord)
	for n := 1; n <= lengsteHale && n <= len(r); n++ {
		d := t.hale[string(r[len(r)-n:])]
		if d == nil {
			break
		}
		// Det ein veit um ein stutt hale, veg som tvo ord attaat.
		sum := d.sum()
		for i := range ut {
			ut[i] = (d[i] + 2*ut[i]) / (sum + 2)
		}
	}
	if d := t.finn(ord); d != nil {
		sum := d.sum()
		for i := range ut {
			ut[i] = (d[i] + ut[i]) / (sum + 1)
		}
	}
	return ut
}

// Vanleg gjev klassone ordet plar ha, den vanlegaste fyrst; tomt naar
// tavla ikkje kjenner ordet.
func (t *Tavla) Vanleg(ord string) []string {
	if t == nil {
		return nil
	}
	d := t.finn(strings.ToLower(ord))
	if d == nil {
		return nil
	}
	return rekkja(*d, nil)
}

// Les gjev klassone ord nummer i kann ha i denne setningi, den likaste
// fyrst. Skiljeteikn er ord for seg. tilbod er klassone ordbøkene hev,
// i deira rekkja. Ei klassa der er mogeleg um tavla aldri hev set henne,
// og rekkja veg med naar tavla ikkje kjenner ordet i nokor av deim.
func (t *Tavla) Les(setning []string, i int, tilbod []string) []string {
	if t == nil || i < 0 || i >= len(setning) {
		return nil
	}
	alle := tilbod
	d := t.finn(strings.ToLower(setning[i]))
	if d != nil && slices.ContainsFunc(rekkja(*d, nil),
		func(k string) bool { return slices.Contains(tilbod, k) }) {
		tilbod = nil
	}
	return rekkja(t.vegne(setning, i, alle)[i], tilbod)
}

func rekkja(d fordeling, tilbod []string) []string {
	vekt := map[string]float64{}
	var ut []string
	for i, p := range d[:Teikn] {
		k := Klassor[i]
		if p > 0 && !slices.Contains(ut, k) {
			ut = append(ut, k)
		}
		vekt[k] += p
	}
	for i, k := range tilbod {
		vekt[k] /= float64(1 + i)
	}
	slices.SortStableFunc(ut, func(a, b string) int {
		return cmp.Compare(vekt[b], vekt[a])
	})
	return ut
}

// vegne veg slagi for kvart ord mot grannane paa baae sidor
// (fram-og-attende i ei skjult Markov-kjeda). tilbod gjeld ord nummer nr.
func (t *Tavla) vegne(setning []string, nr int,
	tilbod []string) []fordeling {
	n := len(setning)
	ut := make([]fordeling, n)
	syn := make([]fordeling, n)
	for i, o := range setning {
		var hev []string
		if i == nr {
			hev = tilbod
		}
		syn[i] = t.syn(o, i == 0 || setning[i-1] == "\n", hev)
	}
	var fram fordeling
	for i := range setning {
		var no fordeling
		for b := range no {
			if i == 0 {
				no[b] = t.steg[mengd][b]
			} else {
				for a, p := range fram {
					no[b] += p * t.steg[a][b]
				}
			}
			no[b] *= syn[i][b]
		}
		fram = jamna(no)
		ut[i] = fram
	}
	var att fordeling
	for a := range att {
		att[a] = t.steg[a][mengd]
	}
	for i := n - 1; i >= 0; i-- {
		for a := range ut[i] {
			ut[i][a] *= att[a]
		}
		ut[i] = jamna(ut[i])
		var no fordeling
		for a := range no {
			for b := range att {
				no[a] += t.steg[a][b] * syn[i][b] * att[b]
			}
		}
		att = jamna(no)
	}
	return ut
}

// syn er kor godt ordet høver til kvart slag.
func (t *Tavla) syn(ord string, fyrst bool, tilbod []string) fordeling {
	var ut fordeling
	stor := false
	bokstav := false
	for i, r := range ord {
		if unicode.IsLetter(r) {
			bokstav = true
			stor = stor || i == 0 && unicode.IsUpper(r)
		}
	}
	if !bokstav && t.ord[ord] == nil {
		ut[Teikn] = 1
		return ut
	}
	liten := strings.ToLower(ord)
	ut = t.likt(liten)
	// Ei klassa i ordbøkene veg som um ho var sedd éin gong: mykje for
	// eit sjeldsynt ord, ingenting for «på».
	sett := 1.0
	if d := t.finn(liten); d != nil {
		sett += d.sum()
	}
	for _, k := range tilbod {
		heile := 0.0
		for i, p := range t.slag {
			if Klassor[i] == k {
				heile += p
			}
		}
		for i, p := range t.slag {
			if Klassor[i] == k {
				ut[i] += p / heile / sett
			}
		}
	}
	for i := range ut {
		ut[i] /= t.slag[i]
	}
	// Stor bokstav inne i setningi er eit namn, eller eit namnord slik
	// Ibsen skreiv deim.
	if stor && !fyrst {
		ut[Namnord] *= 10
		ut[Eigennamn] *= 10
	}
	return jamna(ut)
}

func jamna(f fordeling) fordeling {
	sum := f.sum()
	if sum == 0 {
		return f
	}
	for i := range f {
		f[i] /= sum
	}
	return f
}
