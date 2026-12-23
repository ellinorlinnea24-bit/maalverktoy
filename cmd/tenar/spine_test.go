package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/epub"
)

// Kvar tittel skal inn paa ryggen, og han skal vera leseleg.
func TestBryt(t *testing.T) {
	langt := strings.Repeat("Katten søv i sola heile dagen ", 8)
	for _, p := range []struct {
		tittel, vil string
		grad        int
	}{
		{"Katten", "Katten", 17},
		{"Ei lita soga um katten som søv i tunet",
			"Ei lita soga um katten|som søv i tunet", 15},
		{langt, "", 13},
		{strings.Repeat("katt", 12), strings.Repeat("katt", 12), 0},
		{"", "", 17},
	} {
		l, grad := bryt(p.tittel)
		if p.vil != "" && strings.Join(l, "|") != p.vil ||
			p.grad != 0 && grad < p.grad {
			t.Errorf("%.40q: %q i %d px", p.tittel, l, grad)
		}
		if n := lengst(l, grad); n > ryggrom {
			t.Errorf("%.40q er %.0f px lang", p.tittel, n)
		}
		if strings.Join(l, " ") != strings.TrimSpace(p.tittel) {
			t.Errorf("%.40q vantar ord: %q", p.tittel, l)
		}
	}
	for inn, vil := range map[string]string{
		"Katten: Ei soga (2. utg.)": "Katten",
		"Ny: Ei soga":               "Ny: Ei soga",
	} {
		if s := ryggtittel(inn); s != vil {
			t.Errorf("%q: %q", inn, s)
		}
	}
}

// Samlingi kjem or books.txt, og elles av maalet. Hyllone stend i si
// faste rekkjefylgja, og ei ukjend samling kjem sist.
func TestSamlingar(t *testing.T) {
	mappe := t.TempDir()
	for _, n := range []string{"hund", "katt", "rev"} {
		skrivEpub(t, filepath.Join(mappe, n+".epub"), n, "Mjau.")
	}
	err := os.WriteFile(filepath.Join(mappe, epub.Rettetavla), []byte(
		"katt | | | | | Dyr\n"+
			"hund | | Ola Prøve | | | Samfunn\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	b := &Bibliotek{verk: &Verk{}, egne: opnaKatalog(mappe, "")}
	b.loadOwn(t.TempDir())
	b.egne = opnaKatalog(mappe, "")
	side := func(q string) hylleside {
		v, _ := url.ParseQuery(q)
		return b.hylleside(b.lesHylleval(v))
	}
	var namn []string
	for _, g := range side("").Grupper {
		namn = append(namn, g.Namn+" "+g.Bøker[0].Tittel)
		if g.Bøker[0].Rygg.Forfattar == nil {
			t.Errorf("%s: ryggen vantar namnet", g.Namn)
		}
	}
	if s := strings.Join(namn, ", "); s !=
		"Nynorsk og norrønt rev, Samfunn hund, Dyr katt" {
		t.Error(s)
	}
	if s := titlar(side("collection=Dyr")); s != "katt" {
		t.Error(s)
	}
	// Er forfattaren vald, treng ikkje kvar rygg segja det.
	for _, r := range side("forfattar=Ola+Pr%C3%B8ve").Bøker {
		if r.Rygg.Tittel == nil || r.Rygg.Forfattar != nil {
			t.Errorf("%+v", r.Rygg)
		}
	}
	// Etter forfattar er det éi hylle, med namn og bokstav paa ryggen.
	g := side("sort=forfattar").Grupper
	if len(g) != 1 || len(g[0].Bøker) != 3 {
		t.Fatalf("%d hyllor", len(g))
	}
	var s string
	for _, r := range g[0].Bøker {
		s += r.Tittel + r.Rygg.Bokstav + strings.Join(
			r.Rygg.Forfattar, "") + " "
	}
	if s != "hundPOla Prøve kattTKari Testar revKari Testar " {
		t.Error(s)
	}
	if bokstaven("Ivar Aasen") != "Å" || bokstaven("") != "" {
		t.Error("bokstaven")
	}
}

// Tvo bøker attmed kvarandre hev aldri same fargen, korkje etter samling
// eller etter forfattar.
func TestFargelegg(t *testing.T) {
	h := &hylle{}
	for i := range 60 {
		h.verk = append(h.verk, &hyllebok{Farge: i % 2,
			Tittel:    string(rune('a' + i*7%60)),
			Forfattar: string(rune('a' + i*11%60)),
			Samling:   samlingNorsk, Aar: 1 + i*13%60})
		if i%3 == 0 {
			h.verk[i].Samling = samlingEngelsk
		}
	}
	h.fargelegg()
	var rader []*hyllerad
	for _, bk := range h.verk {
		rader = append(rader, &hyllerad{hyllebok: bk})
	}
	for _, etter := range []string{etterSamling, etterForfattar} {
		sorter(rader, etter, false)
		for i := 1; i < len(rader); i++ {
			if rader[i].Farge == rader[i-1].Farge {
				t.Errorf("%s: %d og %d er like", etter, i-1, i)
			}
		}
	}
}
