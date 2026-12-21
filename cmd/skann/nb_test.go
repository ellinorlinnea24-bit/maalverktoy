package main

import (
	"strings"
	"testing"
)

func TestJoinHyphenAndPageMark(t *testing.T) {
	j := &joiner{hyphened: map[string]bool{"sol-huset": true},
		plain: map[string]bool{}}
	cases := []struct {
		lines []string
		want  string
	}{
		{[]string{"Ho sette seg ved vind-", "auga og venta"},
			"Ho sette seg ved vindauga og venta"},
		{[]string{"ei gammal stall-", "lykt"},
			"ei gammal stall-lykt"},
		{[]string{"inn i Sol-", "huset no"},
			"inn i Sol-huset no"},
		{[]string{"Ho sette seg ved vind-",
			markOpen + "[s. 8]" + markClose + "auga og venta"},
			"Ho sette seg ved vindauga [s. 8] og venta"},
		{[]string{markOpen + "[s. 5]" + markClose + "- Kom no inn",
			"att til meg - sa ho"},
			"[s. 5] – Kom no inn att til meg – sa ho"},
	}
	for _, c := range cases {
		if got := j.join(c.lines); got != c.want {
			t.Errorf("join %q\n got %q\nwant %q", c.lines, got,
				c.want)
		}
	}
}

func TestStandardFixes(t *testing.T) {
	var log strings.Builder
	in := "Det regna lenge. 1 morgon var alt vått. Ho gløymde à " +
		"lukke. Side 1 av 2. Eg og Per, du og."
	want := "Det regna lenge. I morgon var alt vått. Ho gløymde å " +
		"lukke. Side 1 av 2. Eg og Per, du òg."
	if got := standardFixes(in, &log); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestReplaceWord(t *testing.T) {
	got, n := replaceWord("deg óg, óg óg. lóg", "óg", "òg")
	if got != "deg òg, òg òg. lóg" || n != 3 {
		t.Errorf("got %q, %d", got, n)
	}
}

func TestAutofix(t *testing.T) {
	k := known{"lampa": true, "òg": true, "idé": true, "ide": false,
		"skulen": true, "nei": true}
	delete(k, "ide")
	var log strings.Builder
	in := "Iampa lyste, han óg. Ein ide om Skuien. Neil"
	want := "lampa lyste, han óg. Ein idé om Skulen. Nei!"
	if got := autofix(in, k, &log); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestUnknownWordsHavePages(t *testing.T) {
	k := known{"han": true, "gjekk": true}
	text := "[s. 5] Han gjekk morkande [s. 6] morkande han"
	u := unknownWords(text, k)
	s := u["morkande"]
	if s == nil || s.n != 2 || strings.Join(s.pages, ",") != "5,6" {
		t.Errorf("got %+v", s)
	}
}

func TestRepairLabels(t *testing.T) {
	in := []string{"", "", "148", "149", "10", "11", "", "", "152",
		"153", ""}
	want := []string{"", "", "148", "149", "150", "151", "", "",
		"152", "153", ""}
	in2 := []string{"7", "8", "", "", "11"}
	want2 := []string{"7", "8", "9", "10", "11"}
	for c, l := range [][2][]string{{in, want}, {in2, want2}} {
		var ps []nbPage
		for _, s := range l[0] {
			ps = append(ps, nbPage{label: s})
		}
		repairLabels(ps)
		for i, p := range ps {
			if p.label != l[1][i] {
				t.Errorf("case %d page %d: %q, want %q", c, i,
					p.label, l[1][i])
			}
		}
	}
}

func TestCatalogue(t *testing.T) {
	md := catalogue(map[string]string{
		"Tittel":    "Steinbrua : roman",
		"Forfatter": "Nordmo, Kari (1901-1980)",
		"Publisert": "Oslo:Fjordforlaget, 1955",
	}, "")
	if md.Title != "Steinbrua" || md.Subtitle != "roman" ||
		md.Author != "Kari Nordmo" || md.Year != "1955" {
		t.Errorf("got %+v", md)
	}
}
