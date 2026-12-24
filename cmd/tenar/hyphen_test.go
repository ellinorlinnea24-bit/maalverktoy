package main

import (
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

const hyphenMark = `<i class="hyphen"></i>`

func prose(runs ...bok.Bit) *bok.Blokk {
	return &bok.Blokk{Id: "a1.b1", Slag: bok.Avsnitt, Bitar: runs}
}

// The marks are the only difference: without them the page is the one a
// language with no rules gets.
func TestHyphensAddNoText(t *testing.T) {
	k := epub.Kapittel{Blokker: []*bok.Blokk{
		prose(bok.Bit{T: "Vinterlandet & kaffi"}, bok.Bit{T: "kvil",
			Kursiv: true}, bok.Bit{Side: 7}, bok.Bit{T: "den\nkom."}),
		{Id: "a1.b2", Slag: bok.Note, Nr: "1",
			Bitar: []bok.Bit{{T: "Forteljingane om noko."}}},
	}}
	got, plain := string(k.Sats("nn")), string(k.Sats("en"))
	if strings.ReplaceAll(got, hyphenMark, "") != plain {
		t.Errorf("not the same page:\n%s\n%s", got, plain)
	}
	s := strings.ReplaceAll(got, hyphenMark, "|")
	for _, want := range []string{"Vin|ter|lan|det &amp; kaffi<em>|kvil</em>",
		`data-side="7"></span>|den<br>kom.`, "For|tel|jin|ga|ne om"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is not in\n%s", want, s)
		}
	}
	if strings.Contains(plain, "hyphen") {
		t.Errorf("English is split: %s", plain)
	}
}

func TestHyphensOnlyInProse(t *testing.T) {
	const word = "vinterlandet og meir"
	run := bok.Bit{T: word}
	for name, b := range map[string]*bok.Blokk{
		"verse":   {Slag: bok.Vers, Bitar: []bok.Bit{run}},
		"heading": {Slag: bok.Yverskrift, Bitar: []bok.Bit{run}},
		"code":    {Slag: bok.Code, Bitar: []bok.Bit{run}},
		"table":   {Slag: bok.Tabell, Bitar: []bok.Bit{run}},
		"speaker": {Slag: bok.Talar, Bitar: []bok.Bit{run}},
		"rights": {Slag: bok.Avsnitt, Role: "rights",
			Bitar: []bok.Bit{run}},
		"danish": {Slag: bok.Avsnitt, Maal: "da", Bitar: []bok.Bit{run}},
		"a word of code": prose(bok.Bit{T: "vinterlandet", Code: true},
			bok.Bit{T: " og meir"}),
	} {
		s := string(epub.Sats([]*bok.Blokk{b}, "nn"))
		if strings.Contains(s, hyphenMark) {
			t.Errorf("%s is split: %s", name, s)
		}
	}
	for _, b := range []*bok.Blokk{prose(run),
		{Slag: bok.Avsnitt, Maal: "nn", Bitar: []bok.Bit{run}}} {
		if s := string(epub.Prose(b, "nn")); !strings.Contains(s,
			hyphenMark) {
			t.Errorf("not split: %s", s)
		}
	}
}
