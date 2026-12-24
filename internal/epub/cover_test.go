package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// coverbok skriv ei oppdikta bok med tri bilete: eit umslag, eit merke
// og ei teikning. sidor er lesestigen.
func coverbok(t *testing.T, meta, eigen string, sidor ...string) *Bok {
	t.Helper()
	sti := filepath.Join(t.TempDir(), "prøve.epub")
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	legg := func(namn, s string) {
		w, err := z.Create(namn)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	post, stig := "", ""
	for i, s := range sidor {
		n := string(rune('a' + i))
		legg("o/"+n+".xhtml", "<body>"+s+"</body>")
		post += `<item id="` + n + `" href="` + n +
			`.xhtml" media-type="application/xhtml+xml"/>`
		stig += `<itemref idref="` + n + `"/>`
	}
	legg("o/ute.png", strek(300, 480))
	legg("o/min-cover.png", strek(310, 490))
	legg("o/merke.png", strek(400, 200))
	legg("META-INF/container.xml", `<container><rootfiles><rootfile `+
		`full-path="o/b.opf"/></rootfiles></container>`)
	legg("o/b.opf", `<package><metadata><title>Katten</title>`+meta+
		`</metadata><manifest><item id="ute" href="ute.png" `+
		`media-type="image/png" properties="`+eigen+`"/>`+
		`<item id="merke" href="merke.png" media-type="image/png"/>`+
		post+`</manifest><spine>`+stig+`</spine></package>`)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	b, err := Les(sti)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCover(t *testing.T) {
	const (
		tekst = "<p>Katten søv i vindauga heile dagen.</p>"
		ute   = `<img src="ute.png"/>`
		merke = `<img src="merke.png"/>`
		meta  = `<meta name="cover" content="ute"/>`
	)
	for _, d := range []struct {
		namn, meta, eigen string
		sidor             []string
		vil               string // biletet, eller tomt
		kapittel          int
		fyrste            bool // umslaget er fyrste kapitlet
	}{
		{"EPUB 3", "", "svg cover-image", []string{tekst}, "ute.png",
			1, false},
		{"EPUB 2", meta, "", []string{tekst}, "ute.png", 1, false},
		{"stigen for id-en", `<meta name="cover" content="ute.png"/>`,
			"", []string{tekst}, "ute.png", 1, false},
		{"merkt, og ei sida for seg", meta, "",
			[]string{ute, tekst}, "ute.png", 1, false},
		{"berre ei sida for seg", "", "", []string{ute, tekst},
			"ute.png", 1, false},
		{"merket til forlaget", "", "", []string{merke, tekst}, "", 1,
			false},
		{"øvst paa tittelbladet", "", "",
			[]string{`<img src="min-cover.png"/>` + tekst},
			"min-cover.png", 1, false},
		{"ei teikning øvst", "", "", []string{ute + tekst}, "", 1,
			false},
		{"sida heiter noko", meta, "",
			[]string{"<p>Omslag</p>" + ute, tekst}, "ute.png", 2,
			true},
		{"tittelblad med same biletet", meta, "",
			[]string{ute + tekst, tekst}, "ute.png", 2, false},
		{"tvo bilete", meta, "",
			[]string{"<p>Omslag</p>" + ute + merke, tekst},
			"ute.png", 2, false},
		{"peikar paa ei sida", `<meta name="cover" content="a"/>`, "",
			[]string{tekst}, "", 1, false},
		{"ingen", "", "", []string{tekst}, "", 1, false},
	} {
		b := coverbok(t, d.meta, d.eigen, d.sidor...)
		fekk := ""
		if b.Cover != nil {
			fekk = b.Cover.Src
			if b.Cover.Width < 300 || b.Cover.Height < 480 {
				t.Errorf("%s: maalet %+v", d.namn, b.Cover)
			}
		}
		if fekk != d.vil || len(b.Kapittel) != d.kapittel ||
			b.Kapittel[0].Cover != d.fyrste {
			t.Errorf("%s: %q, %d kapittel, fyrste %v", d.namn, fekk,
				len(b.Kapittel), b.Kapittel[0].Cover)
		}
	}
}
