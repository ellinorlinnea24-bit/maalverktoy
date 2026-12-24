package bok

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func block(kind, t string) *Blokk {
	return &Blokk{Slag: kind, Bitar: []Bit{{T: t}}}
}

// Dømi er sams for lesarane: telefonen hev den same fili, byte for byte.
func TestHeadingVectors(t *testing.T) {
	raw, err := os.ReadFile("../../vectors/headings.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Book struct {
			Lang   string
			Blocks []struct{ Kind, Text string }
		}
		Cases []struct {
			In, Out, Source, Lang string
			Name                  bool
		}
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b := &Bok{Maal: v.Book.Lang, Delar: []Del{{Tittel: "KAPITTEL"}}}
	for _, x := range v.Book.Blocks {
		b.Delar[0].Blokker = append(b.Delar[0].Blokker,
			block(x.Kind, x.Text))
	}
	h := NewHeadings(b)
	if len(v.Cases) < 40 {
		t.Errorf("%d cases", len(v.Cases))
	}
	for _, c := range v.Cases {
		got := h.Spell(c.In, c.Source, c.Lang)
		if c.Name {
			got = Name(c.In, c.Source)
		}
		if got != c.Out {
			t.Errorf("%q: %q, want %q", c.In, got, c.Out)
		}
	}
}

func TestSpellingKeepsLength(t *testing.T) {
	h := NewHeadings(&Bok{Maal: "nn"})
	for _, s := range []string{"İSTANBUL", "STRASİE ẞ", "ΟΔΥΣΣΕΥΣ",
		"A\tB\nCD", "E\u0301COLE", "ÅSE Æ. ØDEGÅRD", "LØRDAG — I"} {
		for _, got := range []string{Name(s, ""), h.Spell(s, "", "")} {
			same := strings.EqualFold(s,
				strings.ReplaceAll(got, "ς", "σ"))
			if Lengd(got) != Lengd(s) ||
				!same && !strings.Contains(s, "İ") {
				t.Errorf("%q: %q", s, got)
			}
		}
	}
	if got := Name("ΟΔΥΣΣΕΥΣ", ""); got != "Οδυσσευς" {
		t.Error(got)
	}
	if got := Name("KING'S ROAD", ""); got != "King's Road" {
		t.Error(got)
	}
}
