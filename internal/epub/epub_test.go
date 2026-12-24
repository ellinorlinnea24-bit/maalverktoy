package epub

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html/atom"
)

// Testboki er oppdikta: ingen tekst her er henta fraa ei verkeleg bok.
var testfiler = map[string]string{
	"META-INF/container.xml": `<?xml version="1.0"?>
<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/pakke.opf"/></rootfiles>
</container>`,
	"OEBPS/pakke.opf": `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title>Prøvebok</dc:title><dc:creator>Testar, Kari</dc:creator>
<dc:language>nn</dc:language></metadata>
<manifest>
<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml"
 properties="nav"/>
<item id="umslag" href="umslag.xhtml" media-type="application/xhtml+xml"/>
<item id="k1" href="tekst/ein.xhtml" media-type="application/xhtml+xml"/>
<item id="k2" href="tekst/to.xhtml" media-type="application/xhtml+xml"/>
</manifest>
<spine><itemref idref="umslag"/><itemref idref="k1"/>
<itemref idref="k2"/></spine>
</package>`,
	"OEBPS/nav.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml"
 xmlns:epub="http://www.idpf.org/2007/ops"><body>
<nav epub:type="toc"><ol>
<li><a href="tekst/ein.xhtml">Fyrste kapitlet</a></li>
<li><a href="tekst/to.xhtml#topp">Andre kapitlet</a></li>
</ol></nav></body></html>`,
	"OEBPS/umslag.xhtml": `<html><body>
<img src="umslag.jpg"/></body></html>`,
	"OEBPS/tekst/ein.xhtml": `<html><body><div class="ramme">
<h1>Ein</h1>
<p class="fyrst">Grauten kokar <i>sakte</i> paa omnen.<sup><a
 href="#n1">1</a></sup></p>
<p class="vidare">Katten søv i <span class="kursiv">vindauga</span>.</p>
<div class="footnote" id="n1"><p>Ei note um grauten.</p></div>
</div></body></html>`,
	"OEBPS/tekst/to.xhtml": `<html><body>
<p class="tal">1</p>
` + strings.Repeat(`<p class="l1">Fyrste stutte lina</p>
<p class="l">andre stutte lina</p>
<p class="l">tridje stutte lina</p>
`, 8) + `</body></html>`,
}

func lagTestbok(t *testing.T) string {
	t.Helper()
	sti := filepath.Join(t.TempDir(), "prøve.epub")
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for namn, innhald := range testfiler {
		w, err := z.Create(namn)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(innhald))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return sti
}

func TestLes(t *testing.T) {
	b, err := Les(lagTestbok(t))
	if err != nil {
		t.Fatal(err)
	}
	if b.Tittel != "Prøvebok" || b.Forfattar != "Testar, Kari" ||
		b.Maal != "nn" || b.Id != "prøve" {
		t.Errorf("metadata: %+v", b)
	}
	if len(b.Kapittel) != 2 {
		t.Fatalf("venta 2 kapittel (umslaget utan tekst burt), fekk %d",
			len(b.Kapittel))
	}
	k := b.Kapittel[0]
	if k.Tittel != "Fyrste kapitlet" {
		t.Errorf("tittel fraa nav: %q", k.Tittel)
	}
	sats := string(k.Sats(""))
	for _, skal := range []string{`<h2 class="tekst">Ein</h2>`,
		"<em>sakte</em>", "<em>vindauga</em>",
		`<p class="tekst">Grauten`} {
		if !strings.Contains(sats, skal) {
			t.Errorf("satsen manglar %q:\n%s", skal, sats)
		}
	}
	for _, ikkje := range []string{"<sup>", "img"} {
		if strings.Contains(sats, ikkje) {
			t.Errorf("satsen skulle ikkje ha %q:\n%s", ikkje, sats)
		}
	}
	if b.Kapittel[1].Tittel != "Andre kapitlet" {
		t.Errorf("tittel med #: %q", b.Kapittel[1].Tittel)
	}
}

func TestVers(t *testing.T) {
	b, err := Les(lagTestbok(t))
	if err != nil {
		t.Fatal(err)
	}
	sats := string(b.Kapittel[1].Sats(""))
	if n := strings.Count(sats, "tekst vers"); n != 24 {
		t.Errorf("venta 24 versliner, fekk %d:\n%s", n, sats)
	}
	// l1 er sjeldnare enn l, so l1 byrjar ei ny strofe - men ikkje
	// den fyrste, som kjem rett etter talet.
	if n := strings.Count(sats, "strofe"); n != 7 {
		t.Errorf("venta 7 nye strofer, fekk %d:\n%s", n, sats)
	}
	if strings.Contains(string(b.Kapittel[0].Sats("")), "vers") {
		t.Error("prosa vart rekna som vers")
	}
}

// sats1 set ei einskild sida.
func sats1(xhtml string) Kapittel {
	rot, err := lesXhtml([]byte(xhtml))
	if err != nil {
		panic(err)
	}
	return (&setjar{}).kapittel(finn(rot, atom.Body), nil)
}

// Namni paa dei som talar, vert kjende paa forma: dei kjem att, og
// dei stend aldri tvo i rad. Fyrstelinone i eit dikt gjer ikkje det.
func TestKven(t *testing.T) {
	var spel, dikt strings.Builder
	for i := 0; i < 6; i++ {
		fmt.Fprintf(&spel, `<p class="n">Ola (ler nr %d).</p>`+
			`<p class="v">Lina er %d.</p><p class="v">Ei til.</p>`+
			`<p class="n">Kari.</p>`+
			`<p class="v">Svar %d.</p>`, i, i, i)
	}
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&dikt, `<p class="n">Strofe som byrjar med %d</p>`+
			`<p class="v">og held fram</p>`+
			`<p class="v">til endes</p>`, i)
	}
	set := func(b *strings.Builder) string {
		return string(sats1("<body>" + b.String() + "</body>").Sats(""))
	}
	sats := set(&spel)
	if n := strings.Count(sats, `"tekst kven"`); n != 12 {
		t.Errorf("venta 12 namn, fekk %d:\n%s", n, sats)
	}
	if strings.Contains(sats, "strofe") {
		t.Errorf("lina etter namnet er ikkje ei ny strofe:\n%s", sats)
	}
	sats = set(&dikt)
	if strings.Contains(sats, "kven") {
		t.Errorf("strofene i eit dikt er ikkje namn:\n%s", sats)
	}
}
