package main

import (
	"strings"
	"testing"
)

// Kvar ordklassa skal hava eit namn, og smaaordi skal ikkje falla ut.
func TestKlassor(t *testing.T) {
	for namn, k := range klassetavla {
		if k == klasseUkjend || k.namn() == "" {
			t.Errorf("«%s» hev ingi klassa", namn)
		}
		if lesKlassa(k.namn()) != k {
			t.Errorf("tavla kjenner ikkje «%s»", k.namn())
		}
	}
	for _, namn := range []string{"Pronomen", "Preposisjon",
		"Konjunksjon", "Subjunksjon", "Determinativ",
		"Interjeksjon", "Talord", "Infinitivsmerke", "Eigennamn"} {
		u := ordbokapiUppslag("Nynorskordboka", "Nynorskordboka",
			"gvo", namn, nil, 0, nil, []Tyding{{Tekst: "eit gvo"}})
		if u == nil || len(u.Tydingar) != 1 {
			t.Errorf("%s fall ut: %+v", namn, u)
		}
	}
}

// Klassa stend i si eigi eska; uppslagsordet kann vera eit klassenamn.
func TestNaobKlassa(t *testing.T) {
	for _, d := range []struct{ ledd, vil string }{
		{"pronomen (personlig)", "pronomen"},
		{"preposisjon, adverb", "preposisjon"},
		{"determinativ (kvantor); tradisjonelt: tallord",
			"determinativ"},
	} {
		h := `<h1>verb</h1><div class="ordklasseledd">` + d.ledd +
			`</div><p>UTTALE</p>`
		if a := naobTolk(h, "verb"); a.Ordklasse != d.vil {
			t.Errorf("%s: %q", d.ledd, a.Ordklasse)
		}
	}
}

// Ein artikkel um fleire klassor gjev eitt uppslag til kvar, med dei
// tydingane som er merkte med klassa.
func TestNaobKlassedelar(t *testing.T) {
	tyd := func(nr, merke, tekst string) Tyding {
		ny := Tyding{Nr: nr, Tekst: tekst}
		if merke != "" {
			ny.Kvalifikator = []string{merke}
		}
		return ny
	}
	for _, d := range []struct {
		ledd string
		tyd  []Tyding
		vil  string
	}{
		{"preposisjon, adverb", []Tyding{
			tyd("1", "preposisjon", "a"), tyd("1.1", "", "b"),
			tyd("2", "som adverb i uttrykk med verb", "c"),
			tyd("2.1", "", "d"), tyd("3", "sjeldan", "e")},
			"preposisjon a b, biord c d"},
		{"adverb og adjektiv", []Tyding{
			tyd("1", "adverb og ubøyelig adjektiv", "a"),
			tyd("2", "adverb", "b")}, "biord a b, kjenneord a"},
		{"preposisjon, adverb", []Tyding{tyd("1", "", "a")},
			"preposisjon a, biord a"},
		{"determinativ (kvantor) (tradisjonelt: tallord og " +
			"artikkel), pronomen", []Tyding{tyd("1", "", "a")},
			"determinativ a, pronomen a"},
		{"subjunksjon; tradisjonelt: underordnende konjunksjon",
			[]Tyding{tyd("1", "", "a")}, " a"},
		{"determinativ; tradisjonelt: pronomen",
			[]Tyding{tyd("1", "", "a")}, " a"},
	} {
		a := naobArtikkel{Ord: "gvo", Tydingar: d.tyd,
			Klassor: naobKlassorAv(d.ledd)}
		var fekk []string
		for _, del := range naobKlassedelar(a) {
			s := del.Ordklasse
			for _, x := range del.Tydingar {
				s += " " + x.Tekst
			}
			fekk = append(fekk, s)
		}
		if f := strings.Join(fekk, ", "); f != d.vil {
			t.Errorf("%s: %q, vil ha %q", d.ledd, f, d.vil)
		}
	}
}
