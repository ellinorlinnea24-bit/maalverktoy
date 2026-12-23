package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/draw"
)

// Den ein sist las, stend med framsida ut og fremst paa hylla. Er ingen
// lesen, er det den fyrste med umslag. Hev hylla ikkje noko namn, er det
// rekkjefylgja som gjeld, og boki stend der ho er.
func TestOpna(t *testing.T) {
	naa := time.Now()
	for _, d := range []struct{ namn, hylla, vil string }{
		// a–e; stor bokstav: umslag, tal: kor mange timar sidan lesen
		{"Dyr", "a b C d", "*C a b d"},
		{"Dyr", "a b c", "*a b c"},
		{"Dyr", "a5 B c2 D", "*c2 a5 B D"},
		{"Dyr", "A b c9", "*c9 A b"},
		{"Dyr", "A1 B2", "*A1 B2"},
		{"", "a B c3 d", "a B *c3 d"},
		{"Dyr", "a", "*a"},
	} {
		g := hyllegruppe{Namn: d.namn}
		for _, s := range strings.Fields(d.hylla) {
			r := &hyllerad{hyllebok: &hyllebok{Tittel: s}}
			if s[0] < 'a' {
				r.Front = &front{"x", 2, 3}
			}
			if len(s) > 1 {
				r.Stad = &lesestad{Tid: naa.Add(
					-time.Duration(s[1]-'0') * time.Hour)}
			}
			g.Bøker = append(g.Bøker, r)
		}
		g.opna()
		var ut []string
		for _, r := range g.Bøker {
			s := r.Tittel
			if r.Framme {
				s = "*" + s
			}
			ut = append(ut, s)
		}
		if s := strings.Join(ut, " "); s != d.vil {
			t.Errorf("%q: %q, vil hava %q", d.hylla, s, d.vil)
		}
	}
}

// Skrifti paa ryggen er lett aa lesa, kva farge umslaget so hev.
func TestRyggdrakt(t *testing.T) {
	for r := 0; r < 256; r += 51 {
		for g := 0; g < 256; g += 51 {
			for b := 0; b < 256; b += 51 {
				inn := fmt.Sprintf("#%02x%02x%02x", r, g, b)
				ut, pale := ryggdrakt(inn)
				c, ok := fargeverdi(ut)
				skrift, _ := fargeverdi(ljosSkrift)
				if pale {
					skrift, _ = fargeverdi(mørkSkrift)
				}
				if !ok || skilnad(c, skrift) < minstSkil-0.1 {
					t.Errorf("%s vart %s: %.2f", inn, ut,
						skilnad(c, skrift))
				}
			}
		}
	}
	for inn, vil := range map[string]string{"#ffffff": "#ffffff true",
		"#000000": "#000000 false", "": " false", "raud": " false"} {
		ut, pale := ryggdrakt(inn)
		if s := fmt.Sprint(ut, " ", pale); s != vil {
			t.Errorf("%q: %q", inn, s)
		}
	}
}

// Tittelen gjeng inn paa klædet, òg naar eit ord er langt.
func TestCloth(t *testing.T) {
	for _, s := range []string{"Katten", "Ei lita soga um katten som søv",
		"Kattepusekurvfletteprøva", "A"} {
		for _, c := range []cloth{(&hyllebok{Tittel: s}).Cloth(),
			(&hyllebok{Tittel: s}).ClothSmall()} {
			if strings.Join(c.Tittel, " ") != s || c.Grad <= 0 {
				t.Errorf("%q: %+v", s, c)
			}
		}
		c := (&hyllebok{Tittel: s}).Cloth()
		if w := lengst(c.Tittel, 1) * c.Grad * 176; w > 86.5 {
			t.Errorf("%q er %.0f px breid", s, w)
		}
	}
}

// Umslaget i fili gjev ryggen fargen, og hylla syner det smaatt. Alle tri
// visingane verkar, og den ein valde sist, vert hugsa.
func TestCoversOnShelf(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	mappe := t.TempDir()
	skrivEpub(t, filepath.Join(mappe, "utan.epub"), "Hesten", "Vrinsk.")
	skrivCoverbok(t, filepath.Join(mappe, "raud.epub"))
	k := opnaKatalog(mappe, "")
	x.b.egne.bøker, x.b.egne.etter = k.bøker, k.etter
	x.b.egne.nr.Add(1)

	for sti, vil := range map[string][]string{
		"/?vis=hylle&sort=collection": {"1 0 1"},
		"/?vis=covers&sort=tittel":    {"1 1 0", `loading="lazy"`},
		"/?vis=liste&sort=tittel":     {"0 0 0", "--f:#c81e28;"},
	} {
		w := x.do("GET", sti, owner, "")
		x.want(w, 200)
		s := w.Body.String()
		_, s, _ = strings.Cut(s, `<div id="samling">`)
		// umslag med bilete, klæde (utan Grammatikken), ryggjer
		n := fmt.Sprint(strings.Count(s, `/bok/raud/thumb?v=`),
			strings.Count(s, "Hesten – Kari Testar\">\n        "+
				"<span class=\"cloth-text\""),
			strings.Count(s, "Hesten – Kari Testar\">\n        "+
				"<span class=\"paaskrift\""))
		for i, v := range vil {
			if i == 0 && n != v ||
				i > 0 && !strings.Contains(s, v) {
				t.Errorf("%s: %s, vil hava %q", sti, n, v)
			}
		}
	}
	w := x.do("GET", "/bok/raud/thumb", owner, "")
	x.want(w, 200)
	c, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || c.Height != thumbhogd {
		t.Errorf("%d px, %v", c.Height, err)
	}
	x.want(x.do("GET", "/bok/utan/thumb", owner, ""), 404)
	x.want(x.do("GET", "/bok/raud/front", owner, ""), 200)
	x.want(x.do("GET", "/bok/utan/front", owner, ""), 404)
	x.want(x.do("GET", "/bok/raud/front", friend, ""), 404)
	x.want(x.do("GET", "/bok/raud/thumb", friend, ""), 404)
}

func skrivCoverbok(t *testing.T, sti string) {
	t.Helper()
	b := image.NewRGBA(image.Rect(0, 0, 400, 600))
	draw.Draw(b, b.Bounds(), image.NewUniform(
		color.RGBA{200, 30, 40, 255}), image.Point{}, draw.Src)
	var foto bytes.Buffer
	png.Encode(&foto, b)
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for n, s := range map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile ` +
			`full-path="b.opf"/></rootfiles></container>`,
		"b.opf": `<package><metadata><title>Katten</title>` +
			`<creator>Kari Testar</creator>` +
			`<language>nn</language>` +
			`</metadata><manifest><item id="u" href="ute.png" ` +
			`media-type="image/png" properties="cover-image"/>` +
			`<item id="a" href="a.xhtml" ` +
			`media-type="application/xhtml+xml"/></manifest>` +
			`<spine><itemref idref="a"/></spine></package>`,
		"a.xhtml": `<body><p>Katten søv.</p></body>`,
		"ute.png": foto.String()} {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// Den som hadde lista fyrr det vart tri visingar, hev henne framleis.
func TestGamalVising(t *testing.T) {
	mappe := t.TempDir()
	for raatt, vil := range map[string]string{
		`{"liste":true}`: visListe, `{"liste":false}`: visHylle,
		`{"liste":true,"view":"covers"}`: visCovers,
		`{"view":"rusk"}`:                visHylle} {
		err := os.WriteFile(filepath.Join(mappe, "leseplass.json"),
			[]byte(raatt), 0o600)
		if err != nil {
			t.Fatal(err)
		}
		b := &Bibliotek{plass: lesLeseplassar(mappe)}
		if v := b.lesHylleval(url.Values{}); v.Vis != vil {
			t.Errorf("%s: %s", raatt, v.Vis)
		}
	}
}
