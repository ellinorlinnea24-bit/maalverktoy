package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// All entries here are invented. «*» around text means bold and «_»
// italics; a line starting with a space continues the entry above.
func page(lines ...string) string {
	var b strings.Builder
	put := func(left, height int, text string) {
		fmt.Fprintf(&b, `<text top="1" left="%d" width="9" height="%d"`+
			` font="1">%s</text>`+"\n", left, height, text)
	}
	put(43, 20, "<b>Preface</b>")
	put(333, 66, "<b>A.</b>")
	for _, line := range lines {
		if h, ok := strings.CutPrefix(line, "# "); ok {
			put(43, 27, "<b>"+h+"</b>")
			continue
		}
		left := 43
		if strings.HasPrefix(line, " ") {
			left, line = 64, line[1:]
		}
		for line != "" {
			piece, open, end := line, "", ""
			switch c := line[:1]; c {
			case "*", "_":
				n := strings.Index(line[1:], c)
				piece, line = line[1:n+1], line[n+2:]
				open, end = "<b>", "</b>"
				if c == "_" {
					open, end = "<i>", "</i>"
				}
			default:
				if n := strings.IndexAny(line, "*_"); n > 0 {
					piece = line[:n]
				}
				line = line[len(piece):]
			}
			put(left, 20, open+piece+end)
			left = 200
		}
	}
	return b.String()
}

func parse(lines ...string) []*Article {
	out := parseBook(readEntries(page(lines...)))
	for _, a := range out {
		a.note = ""
	}
	return out
}

func TestArticle(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Article
	}{
		{"*Tullhus* (uu), n. 2, 1) et Huus. G.N. _túllhús_. Hard.",
			Article{Ord: "Tullhus", Uttale: "uu", Slag: noun,
				Kjonn: "inkjekjønn", Homograf: 2,
				Etymon: &Etymon{Ord: "túllhús"}, Maalfore: []string{"Hard."},
				Tyding: "1) et Huus. G.N. túllhús. Hard."}},
		{"*tulla*, v.n. (tull, tall, tullet, u’), at tulle. " +
			"G.N. _tulla (tell, tall)_.",
			Article{Ord: "tulla", Slag: verb, Boying: "sterkt",
				Hovudformer: []string{"tull", "tall", "tullet"},
				Etymon:      &Etymon{"tulla", []string{"tell", "tall"}},
				Tyding:      "at tulle. G.N. tulla (tell, tall)."}},
		{"*vulla*, v.n. (er, var, vullet), at vulle.",
			Article{Ord: "vulla", Slag: verb, Boying: "sterkt",
				Hovudformer: []string{"er", "var", "vullet"},
				Tyding:      "at vulle."}},
		{"*bulla*, v.a. og n. (ar; eller: er, te), at bulle.",
			Article{Ord: "bulla", Slag: verb,
				Boying:      "veikt (ar; eller: er, te)",
				Hovudformer: []string{"ar"}, Tyding: "at bulle."}},
		{"*Lull-sjo* (-sjø), el. *Lulla*, m. (Fl. Lullar), en Sjø.",
			Article{Ord: "Lull-sjo", Slag: noun, Kjonn: "hankjønn",
				Variantar: []string{"Lullsjo", "Lull-sjø", "Lulla"},
				Boying:    "Fl. Lullar", Tyding: "en Sjø."}},
		{"*Tolla* (Taalla), f. Snak. Jf. G.N. _tolla_.",
			Article{Ord: "Tolla", Uttale: "Taalla", Slag: noun,
				Kjonn: "hokjønn", Tyding: "Snak. Jf. G.N. tolla."}},
		{"*tulle*, Snak; s. Tull.",
			Article{Ord: "tulle", Slag: unknown, VisTil: "Tull",
				Tyding: "Snak; s. Tull."}},
		{"*Tulle*, s. Tull.",
			Article{Ord: "Tulle", Slag: unknown, VisTil: "Tull"}},
		{"*tullug*, adj. tosset. Afvig. *tollug*, Tel. Alm. i BerG.Nordl.",
			Article{Ord: "tullug", Slag: "kjenneord",
				Maalfore: []string{"Berg.", "Nordl."},
				Tyding: "tosset. Afvig. tollug, Tel. " +
					"Alm. i Berg. Nordl."}},
	} {
		got := parse(c.in)
		if len(got) != 1 {
			t.Errorf("%s: %d articles", c.in, len(got))
			continue
		}
		c.want.ID = "00001"
		if !reflect.DeepEqual(*got[0], c.want) {
			t.Errorf("%s\n got %+v\nwant %+v", c.in, *got[0], c.want)
		}
	}
}

func TestWordsInsideEntry(t *testing.T) {
	got := parse("*Tull*, m. Snak. Form *tulle*, Sdm. – *Tullprat*, n.",
		" tosset Snak. *tullast*, v.n. blive tosset. – Ellers intet.")
	var ord []string
	for _, a := range got {
		ord = append(ord, a.ID+" "+a.Ord+" "+a.VisTil+": "+a.Tyding)
	}
	want := []string{
		"00001 Tull : Snak. Form tulle, Sdm. – Tullprat, n. tosset " +
			"Snak. tullast, v.n. blive tosset. – Ellers intet.",
		"00001.2 Tullprat Tull: tosset Snak.",
		"00001.3 tullast Tull: blive tosset.",
	}
	if !reflect.DeepEqual(ord, want) {
		t.Errorf("got %q", ord)
	}
}

func TestAddenda(t *testing.T) {
	got := parse("*Tull*, m. Snak.", "*Rull*, m. Rulle.",
		"# Tillæg og Rettelser.",
		"*Tull*, m. – Ogsaa: Støi.", "*Null*, n. Intet.")
	if len(got) != 3 {
		t.Fatalf("%d articles", len(got))
	}
	if s := got[0].Tyding; s != "Snak. – Tillæg: Ogsaa: Støi." {
		t.Errorf("got %q", s)
	}
	if got[2].Ord != "Null" || got[2].Bolk != partAddenda {
		t.Errorf("got %+v", got[2])
	}
}

func TestReadEntries(t *testing.T) {
	got := readEntries(page("*Tull*, m. a", " _Norsk Ordbog_", "  b &amp; c",
		"[", "*Null*, n. d.]"))
	if len(got) != 3 || got[0].text != "Tull, m. a b & c" {
		t.Errorf("got %+v", got)
	}
}

// On some pages the lines after the first stand in the margin too.
func TestUnindented(t *testing.T) {
	got := parse("*Tull*, m. a", "b.", "# Enkelte Ord", "*Null*, c.",
		"Anmærkning.")
	if len(got) != 2 || got[0].Tyding != "a b." || got[1].Tyding != "c." {
		t.Errorf("got %+v", got)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "b.xml"), filepath.Join(dir, "d", "a")
	if err := os.WriteFile(in, []byte(page("*Tull*, m. <&")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(in, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var a Article
	if err := json.Unmarshal(b, &a); err != nil || a.Ord != "Tull" {
		t.Errorf("got %s, %v", b, err)
	}
	if err := os.WriteFile(in, []byte("<pdf2xml/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if run(in, out) == nil {
		t.Error("an empty book should be an error")
	}
}
