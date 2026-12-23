package epub

import (
	"fmt"
	"strings"
	"testing"

	"aasen/internal/bok"
)

const huset = `<dc:title>Huset</dc:title><dc:creator>Åse Vik</dc:creator>`

var numbers = strings.Fields("ONE TWO THREE FOUR FIVE SIX SEVEN EIGHT NINE")

const open = "Ho gjekk upp trappa og stod lenge og såg paa den"

// papir er ei bok som hev vore ein PDF: eitt kapittel paa kvar sida, og
// ei setning som gjeng yver paa den neste.
func papir(label func(i int) string, foot func(i int) string) string {
	var s strings.Builder
	s.WriteString("<p>Huset</p><p>Åse Vik</p>")
	for i := range numbers {
		s.WriteString("<p>" + label(i) + "</p>")
		s.WriteString("<p>" + strings.Repeat("Ho gjekk. ", 60) + "</p>")
		s.WriteString("<p>" + open + foot(i) + "<p>store døra.</p>")
	}
	return s.String()
}

func chapter(i int) string { return "CHAPTER " + numbers[i] }

func foot(i int) string {
	return fmt.Sprintf("</p><p>Åse Vik</p><p>Huset </p><p>Page %d</p>", i+1)
}

func TestPaper(t *testing.T) {
	label := func(i int) string {
		if i == 6 { // bolken stend paa si eigi sida
			return "PART TWO" + foot(6) + "<p>" + chapter(i)
		}
		return chapter(i)
	}
	body := papir(label, func(i int) string {
		switch {
		case i == 3: // namnet heng att i avsnittet
			return fmt.Sprintf(" Åse Vik</p><p>Huset</p>"+
				"<p>Page %d</p>", i+1)
		case i == 8: // og her i eit ord
			return " raud-Åse Vik</p><p>Huset</p><p>Page 10</p>" +
				"<p>maala</p><p>Slutt</p>" + foot(10)
		case i > 5:
			return foot(i + 1)
		}
		return foot(i)
	})
	at := strings.Index(body, "<p>CHAPTER SIX") - len("<p>store døra.</p>")
	b := oppdikta(t, huset,
		[2]string{"a.xhtml", "<html><body>" + body[:at]},
		[2]string{"b.xhtml", "<html><body>" +
			body[at:]},
		[2]string{"c.xhtml", "<html><body><h1>Document Outline</h1>" +
			"<ul><li>Chapter One</li></ul>"})
	if len(b.Kapittel) != 10 {
		t.Fatalf("%d kapittel", len(b.Kapittel))
	}
	jamt(t, "fyre", b.Kapittel[0].Tekst, "Huset\nÅse Vik")
	for i, k := range b.Kapittel[1:] {
		jamt(t, "tittel", k.Tittel, chapter(i))
		n := len(k.Blokker)
		if i == 4 { // skiljet millom filene gjeng midt i setningi
			jamt(t, "sist", k.Blokker[n-1].Tekst(), "store døra.")
			continue
		}
		if i == 8 { // «Slutt» er inkje avsnitt som vart skore yver
			jamt(t, "sist", k.Blokker[n-3].Tekst(),
				open+" raud-maala")
			jamt(t, "sist", k.Blokker[n-2].Tekst(), "Slutt")
			continue
		}
		jamt(t, "sist", k.Blokker[n-1].Tekst(), open+" store døra.")
		bolk := ""
		if i >= 6 {
			bolk = "PART TWO"
		}
		jamt(t, "bolk", k.Bolk, bolk)
		if k.Blokker[0].Slag != bok.Yverskrift {
			t.Errorf("%s er %s", k.Tittel, k.Blokker[0].Slag)
		}
	}
}

// Utan prov stend alt som det er.
func TestNoPaper(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
	}{
		{"nummeri er ikkje sidetal", papir(chapter, func(i int) string {
			return fmt.Sprintf("</p><p>%d</p>", i+1)
		}), "<p>7</p>"},
		{"sidetali stig ikkje", papir(chapter, func(i int) string {
			return fmt.Sprintf("</p><p>Page %d</p>", 40-i)
		}), "<p>Page 38</p>"},
		{"tittelen aaleine", papir(chapter, func(i int) string {
			return "</p><p>Huset</p>"
		}), "<p>Huset</p>"},
	} {
		b := oppdikta(t, huset,
			[2]string{"a.xhtml", "<html><body>" + c.body})
		want := strings.Trim(strings.TrimSuffix(c.want, "</p>"), "<p>")
		found := false
		for _, k := range b.Kapittel[1:] {
			for _, bl := range k.Blokker {
				found = found || bl.Tekst() == want
			}
		}
		if !found {
			t.Errorf("%s: «%s» er burte", c.name, want)
		}
	}
	// Ei innhaldslista er ikkje kapittel.
	list := ""
	for i := range numbers {
		list += "<p>" + chapter(i) + "</p>"
	}
	b := oppdikta(t, huset, [2]string{"a.xhtml", "<html><body>" + list})
	if len(b.Kapittel) != 1 ||
		b.Kapittel[0].Blokker[0].Slag != bok.Avsnitt {
		t.Error("innhaldslista vart kapittel")
	}
}

// Hev kapitli yverskrifter fraa fyrr, er «Chapter One» ein lapp.
func TestLabelledHeadings(t *testing.T) {
	var s strings.Builder
	s.WriteString("<html><body>")
	for i := range numbers {
		s.WriteString("<p>" + chapter(i) + "</p>" +
			"<p><img src=\"p.svg\"/></p><h2>Døra</h2><p>" +
			strings.Repeat("Ho gjekk. ", 60) + "</p>")
	}
	b := oppdikta(t, huset, [2]string{"a.xhtml", s.String()},
		[2]string{"p.svg", strek(300, 200)})
	if n := len(b.Kapittel); n != 1 {
		t.Errorf("%d kapittel", n)
	}
	if s := b.Kapittel[0].Blokker[0].Slag; s != bok.Avsnitt {
		t.Errorf("lappen er %s", s)
	}
}

func TestRepeatedLine(t *testing.T) {
	var files [][2]string
	for i := range 10 {
		files = append(files, [2]string{fmt.Sprintf("k%d.xhtml", i),
			fmt.Sprintf("<html><body><p>Kapittel %d.</p>"+
				"<p>Ja.</p><p>Boki høyrer til Guro.</p>", i)})
	}
	b := oppdikta(t, huset, files...)
	for i, k := range b.Kapittel {
		want := "Ja."
		if i == 0 {
			want = "Boki høyrer til Guro."
		}
		jamt(t, "sist", k.edge(true).Tekst(), want)
	}
	few := oppdikta(t, huset, files[:7]...).Kapittel
	if n := len(few[3].Blokker); n != 3 {
		t.Errorf("sju kapittel er for faa, men %d blokker stend", n)
	}
}
