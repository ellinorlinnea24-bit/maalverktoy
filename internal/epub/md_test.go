package epub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/bok"
)

// Teksten her er oppdikta.
const mdBok = `---
title: Katten i kjellaren
subtitle: roman
author: Kari Prøve
year: 1931
published: Oslo:Prøveforlaget, 1931
source: https://example.org/katt
pages: 'merke: [s. N]'
---

# I

## 1

[s. 9] Katten sat i kjellaren og *venta*. Det var mørkt [s. 10] og kaldt.

* * *

– Mjau, sa katten.

## 2

Ei mus kom.

[s. 11] Ho gjekk att.

# II. Loftet

## 3

[s. 12] Katten song:  
Mørkt er det her.  
Kaldt er det her.
`

func TestMd(t *testing.T) {
	b, err := tolkMd("katt", mdBok)
	if err != nil {
		t.Fatal(err)
	}
	if b.Tittel != "Katten i kjellaren" || b.Aar != "1931" ||
		b.Undertittel != "roman" || b.Forfattar != "Kari Prøve" ||
		b.Sider != 12 || b.Kjelde != "https://example.org/katt" {
		t.Errorf("hovudet: %+v", b)
	}
	if len(b.Kapittel) != 3 {
		t.Fatalf("%d kapittel, venta 3", len(b.Kapittel))
	}
	for i, v := range []struct {
		namn string
		side int
	}{{"Kapittel 1", 9}, {"Kapittel 2", 10}, {"Kapittel 3", 12}} {
		k := b.Kapittel[i]
		if k.Namn() != v.namn || k.Side != v.side {
			t.Errorf("kapittel %d: %q side %d, venta %q side %d",
				i, k.Namn(), k.Side, v.namn, v.side)
		}
		if strings.Contains(k.Tekst, "[s.") {
			t.Errorf("sidemerke i teksten: %q", k.Tekst)
		}
	}
	ein := string(b.Kapittel[0].Sats())
	for _, v := range []string{
		`<p class="bokbolk"><span class="part-number">I</span></p>`,
		`<h2 class="tekst number">1</h2>`,
		`id="side10" data-side="10"></span>og kaldt`,
		"<em>venta</em>", `<hr class="skil">`} {
		if !strings.Contains(ein, v) {
			t.Errorf("vantar %q i %s", v, ein)
		}
	}
	if tri := string(b.Kapittel[2].Sats()); !strings.Contains(tri,
		`<span class="part-number named">II. </span>Loftet</p>`) {
		t.Errorf("talet paa bolken stend ikkje for seg: %s", tri)
	}
	if strings.Contains(string(b.Kapittel[1].Sats()), "bokbolk") {
		t.Error("bolktittelen kom att i kapittel 2")
	}
	if n := strings.Count(string(b.Kapittel[2].Sats()), " vers"); n != 3 {
		t.Errorf("%d verseliner, venta 3", n)
	}
}

// «I» er eit tal berre naar det stend punktum eller lineskifte etter.
func TestPartNumber(t *testing.T) {
	for _, v := range []struct {
		bitar []bok.Bit
		vil   string
	}{
		{[]bok.Bit{{T: "I fjøsen"}}, "I fjøsen"},
		{[]bok.Bit{{T: "I "}, {T: "fjøsen", Kursiv: true}},
			"I <em>fjøsen</em>"},
		{[]bok.Bit{{T: "I.fjøsen"}}, "I.fjøsen"},
		{[]bok.Bit{{T: "3 kyr"}}, "3 kyr"},
		{[]bok.Bit{{T: "I"}}, `<span class="part-number">I</span>`},
		{[]bok.Bit{{T: "IV."}}, `<span class="part-number">IV.</span>`},
		{[]bok.Bit{{T: "I. I fjøsen"}},
			`<span class="part-number named">I. </span>I fjøsen`},
		{[]bok.Bit{{T: "I\nI fjøsen"}},
			"<span class=\"part-number named\">I\n</span>I fjøsen"},
		{[]bok.Bit{{T: "2"}, {T: "\nLoftet"}},
			"<span class=\"part-number named\">2\n</span>Loftet"},
	} {
		var s strings.Builder
		teiknBitar(&s, partNumber(&s, v.bitar))
		jamt(t, "bolken", s.String(), v.vil)
	}
}

// Finst same boki som .md og .epub, vert ho lesi éin gong, or .md.
func TestMdFyreEpub(t *testing.T) {
	dir := t.TempDir()
	for namn, s := range map[string]string{"katt.md": mdBok,
		"katt.epub": "ikkje ein zip", "LESMEG.md": "Berre ei fil."} {
		err := os.WriteFile(filepath.Join(dir, namn), []byte(s), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	filer, err := Filer(dir)
	if len(filer) != 2 || err != nil {
		t.Fatalf("filer: %v %v", filer, err)
	}
	if _, err := filer[0].Les(); filer[0].Id != "LESMEG" || err == nil {
		t.Errorf("%s: %v, venta ein feil", filer[0].Id, err)
	}
	b, err := filer[1].Les()
	if err != nil || b.Tittel != "Katten i kjellaren" {
		t.Errorf("%v %v", b, err)
	}
}
