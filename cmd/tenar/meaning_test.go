package main

import (
	"testing"
)

var (
	onlyMeaning = Ordkjelda{Kjelde: "wiktionary", Linor: []string{
		"Danish  noun", "1. vault"}}
	onlyOrigin = Ordkjelda{Kjelde: "wiktionary", Uppslag: []Uppslag{{
		Lemma: "gvelv", Klassa: "namnord", Upphav: []string{"norrønt"}}}}
	both = Ordkjelda{Kjelde: "wiktionary", Linor: onlyMeaning.Linor,
		Uppslag: onlyOrigin.Uppslag}
)

func answerFrom(k ...Ordkjelda) Ordside {
	return Ordside{Ord: "gvelv", Utg: ordutgaave, Kjelder: k}
}

func TestCardHasTheMeaningFromTheLines(t *testing.T) {
	for _, s := range []Ordside{answerFrom(onlyMeaning), answerFrom(both)} {
		pl := s.Plator()
		if len(pl) != 1 || pl[0].Tyding != "vault" ||
			pl[0].Klassa != "namnord" {
			t.Errorf("%+v", pl)
		}
	}
	verb := both
	verb.Uppslag = []Uppslag{{Lemma: "gvelva", Klassa: "gjerningord"}}
	if pl := answerFrom(verb).Plator(); len(pl) != 2 ||
		pl[0].Klassa != "namnord" || pl[1].Tyding != "" {
		t.Errorf("another class: %+v", pl)
	}
}

// Eit heilt svar veit aldri mindre enn det seine.
func TestWholeAnswerKeepsTheMeaning(t *testing.T) {
	late := answerFrom(onlyMeaning)
	late.Late = true
	danish := Ordkjelda{Kjelde: "dansk", Linor: []string{"gvelv  sb."}}
	for _, whole := range []Ordside{answerFrom(onlyOrigin),
		answerFrom(danish), answerFrom()} {
		m := &uppslagsminne{ord: map[string]Ordside{}}
		m.legg("aasen|gvelv", late)
		got := m.legg("aasen|gvelv", whole)
		kept, _ := m.hent("aasen|gvelv")
		if !got.answers() || !kept.answers() || !kept.heil() ||
			len(kept.origins()) != len(whole.origins()) {
			t.Errorf("%+v\nbecame %+v", whole, kept)
		}
		for _, k := range whole.Kjelder {
			if n := len(k.Uppslag); n > 0 &&
				len(kept.Kjelder[0].Uppslag) != n {
				t.Errorf("the origin is gone: %+v", kept)
			}
		}
	}
	// Hev det heile ei tyding sjølv, gjeld det aaleine.
	m := &uppslagsminne{ord: map[string]Ordside{}}
	m.legg("aasen|gvelv", late)
	naob := Ordkjelda{Kjelde: "naob", Uppslag: []Uppslag{{Lemma: "gvelv",
		Klassa: "namnord", Tydingar: []string{"kvelv"}}}}
	if s := m.legg("aasen|gvelv", answerFrom(naob)); len(s.Kjelder) != 1 {
		t.Errorf("%+v", s)
	}
}

// Dei svari som miste tydingi, vert spurde um att; dei hine ikkje.
func TestLostMeaningIsAskedForAgain(t *testing.T) {
	naob := Ordkjelda{Kjelde: "naob", Uppslag: []Uppslag{{Lemma: "gvelv",
		Klassa: "namnord", Tydingar: []string{"kvelv"}}}}
	for _, c := range []struct {
		s    Ordside
		want int
	}{
		{answerFrom(onlyOrigin), 8},
		{answerFrom(onlyMeaning), ordutgaave},
		{answerFrom(naob, onlyOrigin), ordutgaave},
		{answerFrom(), ordutgaave},
	} {
		c.s.Utg = 8
		if got := liftEdition("aasen|gvelv", c.s); got != c.want {
			t.Errorf("%+v: %d", c.s.Kjelder, got)
		}
	}
}
