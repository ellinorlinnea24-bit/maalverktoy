package main

import "testing"

// Eit norrønt ord skal ikkje faa upphavet, bøygningi eller sitati til
// eit moderne ord som liknar.
func TestBerreNorrønt(t *testing.T) {
	upphav := func(klassa, ord, maal, rot string) SogaUpphav {
		return SogaUpphav{Klassa: klassa, Ord: ord,
			Stamme: []SogaLedd{{Maal: maal, Ord: rot}}}
	}
	s := Soga{Ord: "prøva", SitatTal: 4, Fram: &Sitat{Tekst: "nei"},
		Upphav: []SogaUpphav{
			upphav("a", "prøve", "norrønt", "prøva"),
			upphav("b", "prov", "norrønt", "prov"),
			upphav("c", "prøva", "latin", "prøva"),
		},
		Boygning: []SogaTabell{
			{Klassa: "a", Former: []string{"prøve"},
				Kasus: &Kasus{Ord: "prøva"}},
			{Klassa: "b", Former: []string{"prov"}},
		}}
	u := berreNorrønt(s, "prøva")
	if len(u.Upphav) != 1 || u.Upphav[0].Klassa != "a" ||
		u.Upphav[0].Ord != "" {
		t.Errorf("upphav: %+v", u.Upphav)
	}
	if len(u.Boygning) != 1 || u.Boygning[0].Former != nil ||
		u.Boygning[0].Kasus == nil {
		t.Errorf("bøygning: %+v", u.Boygning)
	}
	if u.Fram != nil || u.SitatTal != 0 {
		t.Error("moderne sitat paa eit norrønt ord")
	}
	if s.Upphav[0].Ord != "prøve" {
		t.Error("minnet vart endra")
	}
}
