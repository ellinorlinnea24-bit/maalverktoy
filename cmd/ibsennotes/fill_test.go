package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/tei"
)

const wholePlay = `<x xmlns:H="h"><text><body><div><head>AKT</head>
<H:hisStage>Ei stova.</H:hisStage>
<H:hisSp who="KARI"><H:spOpener><speaker>KARI</speaker></H:spOpener>
<H:hisLg><l>Kua er borte vekk i kveld,</l>
<H:hisStage>(ho lyder)</H:hisStage>
<l>og <emph>ingen</emph> veit kvar ho er.</l></H:hisLg></H:hisSp>
<H:hisSp who="OLA"><speaker>OLA</speaker><l>Eg høyrde ei bjølla &amp;
eit raut.</l></H:hisSp>
<H:hisStage>Dei gjeng ut.</H:hisStage>
<H:hisSp who="KARI"><speaker>KARI</speaker><l>Der stend ho attum
fjøset og ventar.</l></H:hisSp>
<H:hisSp who="MOR"><speaker>MOR</speaker><p>Kom inn, maten er ferdig
no.</p></H:hisSp></div></body></text></x>`

func has(part string) string {
	return `<TEI><teiHeader/><text><body><div><head>AKT</head>` + part +
		`</div></body></text></TEI>`
}

const (
	opening = `<stage>Ei stova.</stage><sp who="#kari">` +
		`<speaker>KARI</speaker><lg><l>Kua er borte vekk i kveld,</l>`
	kariTwo = `<l>Der stend ho attum fjøset og ventar.</l>`
	mother  = `<sp who="#mor"><speaker>MOR</speaker>` +
		`<p>Kom inn, maten er ferdig no.</p></sp>`
	ingen = `<l>og <emph>ingen</emph> veit kvar ho er.</l>`
)

// spoken er stykket som «NAMN: teksti|», med anvisningane i klammer.
func spoken(t *testing.T, text string) string {
	t.Helper()
	s, err := tei.Les("prove", strings.NewReader(text))
	if err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	var out strings.Builder
	for _, b := range s.Akter[0].Blokker {
		if b.Slag == tei.Replikk {
			out.WriteString(b.Kven[0] + ": ")
		}
		for _, p := range b.Avsnitt {
			for _, x := range p.Bitar {
				if x.Anvisning {
					x.Tekst = "[" + x.Tekst + "]"
				}
				out.WriteString(x.Tekst)
			}
			out.WriteString("|")
		}
	}
	return out.String()
}

func TestFill(t *testing.T) {
	const want = "[Ei stova.]|#K: Kua er borte vekk i kveld,|" +
		"[(ho lyder)]|og ingen veit kvar ho er.|" +
		"#O: Eg høyrde ei bjølla & eit raut.|[Dei gjeng ut.]|" +
		"#K: Der stend ho attum fjøset og ventar.|" +
		"#M: Kom inn, maten er ferdig no.|"
	for _, v := range []struct {
		name, has string
		n         filled
	}{
		// Berre det som stend millom replikkane, og ein heil replikk.
		{"replikk", has(opening + ingen + `</lg></sp>` +
			`<sp who="#kari"><speaker>KARI</speaker>` + kariTwo +
			`</sp>` + mother), filled{1, 1, 2}},
		// Slutten paa ein replikk, og byrjingi paa den neste.
		{"halve", has(opening + `</lg></sp><sp who="#kari">` + kariTwo +
			`</sp>` + mother), filled{1, 2, 2}},
		// Namnet vantar òg, so tvo replikkar er vortne éin.
		{"kløyvd", has(opening + `</lg><lg>` + kariTwo + `</lg></sp>` +
			mother), filled{2, 2, 2}},
	} {
		got, n, err := fill([]byte(v.has), []byte(wholePlay))
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		short := strings.NewReplacer("kari: ", "#K: ", "mor: ", "#M: ",
			"OLA: ", "#O: ").Replace(spoken(t, string(got)))
		if short != want {
			t.Errorf("%s:\n%s\nventa\n%s", v.name, short, want)
		}
		if n != v.n {
			t.Errorf("%s: %+v, venta %+v", v.name, n, v.n)
		}
		again, n, err := fill(got, []byte(wholePlay))
		if err != nil || n != (filled{}) || string(again) != string(got) {
			t.Errorf("%s, andre gongen: %+v %v", v.name, n, err)
		}
	}
}

// Skil det midt i ei lina, er kjelda eit handskrift, og ingen ting vert
// sett inn. Fili vert ikkje rørd.
func TestFillManuscript(t *testing.T) {
	text := has(opening + `<l>og ingen veit.</l></lg></sp>` + mother)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "his"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{"prove.xml": text,
		"his/X.xml": wholePlay} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := fillPlay(dir, "prove", "X"); !errors.Is(err,
		errManuscript) {
		t.Errorf("feilen: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "prove.xml"))
	if err != nil || string(got) != text {
		t.Errorf("fili vart endra: %v", err)
	}
}

func TestFillPlay(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "his"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{
		"prove.xml": has(opening + ingen + `</lg></sp>` + mother),
		"his/X.xml": wholePlay} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644)
		if err != nil {
			t.Fatal(err)
		}
	}
	if n, err := fillPlay(dir, "prove", "X"); err != nil ||
		n != (filled{2, 2, 2}) {
		t.Fatalf("%+v %v", n, err)
	}
	s, err := tei.LesFil(filepath.Join(dir, "prove.xml"))
	if err != nil || s.Replikkar != 4 {
		t.Errorf("%d replikkar, %v", s.Replikkar, err)
	}
}
