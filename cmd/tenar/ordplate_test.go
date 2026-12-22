package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestEndingar(t *testing.T) {
	for _, d := range []struct {
		klassa string
		former []string
		vil    string
	}{
		{"namnord", []string{"hus", "huset", "hus", "husa"},
			"-et, –, -a"},
		{"namnord", []string{"bok", "boka", "bøker", "bøkene"},
			"-a, bøker, bøkene"},
		{"namnord", []string{"hus"}, ""},
	} {
		s := SogaTabell{Klassa: d.klassa, Former: d.former}
		if e := s.Endingar(); e != d.vil {
			t.Errorf("%v: %q, vil ha %q", d.former, e, d.vil)
		}
	}
}

func platone(t *testing.T, kjelder string) []Ordplate {
	t.Helper()
	s := Ordside{Ord: "huset", Form: "hus",
		Kjede: []Kjedeledd{{"norrønt", "hús", ""},
			{"urgermansk", "*hūsą", ""}}}
	if err := json.Unmarshal([]byte(kjelder), &s.Kjelder); err != nil {
		t.Fatal(err)
	}
	return s.Plator()
}

// Ei plata per ordklassa, og den som hev tyding, fyrst.
func TestPlator(t *testing.T) {
	p := platone(t, `[{"kjelde":"naob","uppslag":[
		{"lemma":"huse","klassa":"gjerningord"},
		{"lemma":"hus","klassa":"namnord","kjoen":"inkjekjøn",
		 "tydingar":["bygning; bustad"],"tal":4}]}]`)
	if len(p) != 2 || p[0].Lemma != "hus" || p[0].Tal != 4 ||
		p[0].Tyding == "" || p[1].Lemma != "huse" {
		t.Fatalf("%+v", p)
	}
	if s := p[0].Steg; len(s) != 2 || s[0].Ord != "hús" ||
		s[1].Maal != "i dag" || s[1].Ord != "hus" {
		t.Errorf("steg: %+v", s)
	}
	// Eit norrønt ord er ikkje i dag.
	p = platone(t, `[{"kjelde":"zoega","uppslag":[
		{"lemma":"hús","klassa":"namnord","tydingar":["house"]}]}]`)
	if s := p[0].Steg; len(s) != 2 || s[1].Maal != "norrønt" {
		t.Errorf("norrønt steg: %+v", s)
	}
}

func TestSpreidde(t *testing.T) {
	var alle []Sitat
	for i := 0; i < 50; i++ {
		alle = append(alle, Sitat{Klassa: "namnord",
			Tekst: fmt.Sprint(i)})
	}
	alle = append(alle, Sitat{Klassa: "gjerningord", Tekst: "x"})
	ut := spreidde(alle)
	if len(ut) != sogaSitat+1 || ut[0].Tekst != "0" ||
		ut[len(ut)-1].Tekst != "x" {
		t.Errorf("%d sitat: %+v", len(ut), ut)
	}
}

func TestReineLinor(t *testing.T) {
	ut := reineLinor([]string{"Ordbok  hus", "former: hus, huset",
		"artikkel: hus", "https://example.org", "1. bygning",
		"upphav: ikkje lagra", "hent sida"})
	if len(ut) != 2 || ut[1] != "1. bygning" {
		t.Errorf("%q", ut)
	}
}
