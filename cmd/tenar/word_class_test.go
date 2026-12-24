package main

import (
	"encoding/json"
	"strings"
	"testing"

	"aasen/internal/bok"
)

func TestSetningAv(t *testing.T) {
	const tekst = "Ho gjekk. Han såg på meg, og\nmeg var kald! Meg?"
	for _, d := range []struct {
		ord string
		nr  int
		vil string
		i   int
	}{
		{"meg", 0, "Han såg på meg , og | meg var kald !", 3},
		{"meg", 1, "Han såg på meg , og | meg var kald !", 7},
		{"Ho", 0, "Ho gjekk .", 0},
		{"Meg", 0, "Meg ?", 0},
		{"meg", 2, "", -1},
	} {
		s, i := setningAv(tekst, d.ord, d.nr)
		if i != d.i {
			t.Errorf("%s %d: plass %d, vil ha %d", d.ord, d.nr,
				i, d.i)
			continue
		}
		fekk := strings.ReplaceAll(strings.Join(s, " "), "\n", "|")
		if i >= 0 && fekk != d.vil {
			t.Errorf("%s %d: %q", d.ord, d.nr, fekk)
		}
	}
}

// klassebok er ei bok med eit avsnitt, eit vers og ei tvimaalt strofa.
func klassebok() *Bibliotek {
	linor := func(id, slag, maal, par, tekst string,
		fyrst bool) *bok.Blokk {
		return &bok.Blokk{Id: id, Slag: slag, Maal: maal, Par: par,
			Fyrst: fyrst, Bitar: []bok.Bit{{T: tekst}}}
	}
	return &Bibliotek{modell: modellar{"gvo": {Id: "gvo", Maal: "nn",
		Delar: []bok.Del{{Id: "a1", Blokker: []*bok.Blokk{
			linor("b1", bok.Avsnitt, "", "",
				"Eg gvek. Eg ser.", false),
			linor("b2", bok.Vers, "", "", "Eg gjekk ut", true),
			linor("b3", bok.Vers, "", "", "og Eg song", false),
			linor("b4", bok.Vers, "", "", "Eg kvilte", true),
			linor("b5", bok.Vers, "non", "1", "ek svaf", true),
			linor("b6", bok.Vers, "", "1", "eg svav", true),
		}}}}}}
}

func TestSetning(t *testing.T) {
	b := klassebok()
	for _, d := range []struct {
		ord  string
		stad ordstad
		vil  string
		i    int
	}{
		{"Eg", ordstad{"gvo", "", "b1", 1}, "Eg ser .", 0},
		{"Eg", ordstad{"gvo", "", "b3", 0},
			"Eg gjekk ut | og Eg song", 5},
		{"eg", ordstad{"gvo", "nn", "b5", 0}, "eg svav", 0},
		{"Eg", ordstad{"gvo", "", "b9", 0}, "", -1},
		{"Eg", ordstad{"gvo", "", "b1", -1}, "", -1},
	} {
		s, i := b.setning(d.ord, d.stad)
		fekk := strings.ReplaceAll(strings.Join(s, " "), "\n", "|")
		fekk = strings.TrimSuffix(fekk, " |")
		if i != d.i || i >= 0 && fekk != d.vil {
			t.Errorf("%+v: %q %d", d.stad, fekk, i)
		}
	}
}

// Rekkja ordnar det ordbøkene hev, og legg aldri noko til.
func TestRekkja(t *testing.T) {
	s := Ordside{Ord: "meg", Rekkja: []string{"pronomen", "bindeord",
		"gjerningord"}}
	err := json.Unmarshal([]byte(`[{"kjelde":"ordbokapi","uppslag":[
		{"lemma":"gvek","klassa":"namnord","tydingar":["ein gvek"]},
		{"lemma":"mige","klassa":"gjerningord","tydingar":["gvo"]},
		{"lemma":"eg","klassa":"pronomen","tydingar":["talaren"]}
		]}]`), &s.Kjelder)
	if err != nil {
		t.Fatal(err)
	}
	var fekk []string
	for _, p := range s.Plator() {
		fekk = append(fekk, p.Klassa)
	}
	if f := strings.Join(fekk, " "); f !=
		"pronomen gjerningord namnord" {
		t.Errorf("platone er %s", f)
	}
}

// Den gamle og den nye forma svarar i lag: «hende» er baae ordi.
func TestSlaaSaman(t *testing.T) {
	var a, b []Ordkjelda
	for tekst, til := range map[string]*[]Ordkjelda{
		`[{"kjelde":"naob","uppslag":[{"lemma":"gvenne"}]}]`: &a,
		`[{"kjelde":"naob","uppslag":[{"lemma":"gvende"}]},
		  {"kjelde":"dansk","linor":["gvende"]}]`: &b} {
		if err := json.Unmarshal([]byte(tekst), til); err != nil {
			t.Fatal(err)
		}
	}
	k := slaaSaman(a, b)
	if len(k) != 2 || len(k[0].Uppslag) != 2 ||
		k[0].Uppslag[0].Lemma != "gvenne" || len(k[1].Linor) != 1 {
		t.Errorf("%+v", k)
	}
	if len(a[0].Uppslag) != 1 {
		t.Error("svaret som kom inn, vart endra")
	}
}

// Eit gamalt svar um eit smaaord vert spurt um paa nytt.
func TestVantarSmaaord(t *testing.T) {
	for nykel, vil := range map[string]bool{"nn|meg": true,
		"nn|bok": false, "non|ok": false, "nn|gvelva": false} {
		if vantarSmaaord(nykel, Ordside{Utg: 3}) != vil {
			t.Errorf("%s: vil ha %v", nykel, vil)
		}
	}
	if vantarSmaaord("nn|meg", Ordside{Utg: 4}) {
		t.Error("eit nytt svar vart kasta")
	}
}

// Eit gamalt svar um eit ord med ò kann vera um eit anna ord.
func TestMisstBokstav(t *testing.T) {
	for nykel, vil := range map[string]bool{"nn|gvòg": true,
		"ibsen|gvór": true, "nn|gvog": false, "non|gvól": false} {
		if misstBokstav(nykel, Ordside{Utg: 4}) != vil {
			t.Errorf("%s: vil ha %v", nykel, vil)
		}
		if misstBokstav(nykel, Ordside{Utg: 5}) {
			t.Errorf("%s: eit nytt svar vart kasta", nykel)
		}
	}
}
