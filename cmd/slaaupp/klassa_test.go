package main

import "testing"

// Kvar ordklassa skal hava eit namn, og smaaordi skal ikkje falla ut.
func TestKlassor(t *testing.T) {
	for namn, k := range klassetavla {
		if k == klasseUkjend || k.namn() == "" {
			t.Errorf("«%s» hev ingi klassa", namn)
		}
	}
	for _, namn := range []string{"Pronomen", "Preposisjon",
		"Konjunksjon", "Subjunksjon", "Determinativ",
		"Interjeksjon"} {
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
