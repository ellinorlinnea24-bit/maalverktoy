package epub

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/draw"
)

// Umslaget vert krympt, fargen er den som fyller mest, og ei teikning
// held tittelen sin.
func TestThumb(t *testing.T) {
	raud := color.RGBA{200, 30, 40, 255}
	b := image.NewRGBA(image.Rect(0, 0, 400, 600))
	draw.Draw(b, b.Bounds(), image.NewUniform(raud), image.Point{},
		draw.Src)
	r := rand.New(rand.NewSource(1))
	for i := range 400 * 150 { // eit foto er aldri heilt slett
		g := uint8(r.Intn(256))
		b.Set(i%400, i/400, color.RGBA{g, g, g, 255})
	}
	var foto bytes.Buffer
	png.Encode(&foto, b)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" ` +
		`viewBox="0 0 400 600">` +
		`<image href="data:image/png;base64,` +
		base64.StdEncoding.EncodeToString(foto.Bytes()) +
		`"/><text>Katten</text></svg>`

	sti := filepath.Join(t.TempDir(), "b.epub")
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, s := range map[string]string{"ute.png": foto.String(),
		"ute.svg": svg, "tom.svg": "<svg/>", "rusk.jpg": "rusk"} {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	f.Close()

	raatt, slag, err := Thumb(sti, "ute.png", 300)
	if err != nil || slag != "image/jpeg" {
		t.Fatal(slag, err)
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(raatt))
	if err != nil || c.Width != 200 || c.Height != 300 {
		t.Errorf("%d × %d, %v", c.Width, c.Height, err)
	}
	raatt, slag, err = Thumb(sti, "ute.svg", 300)
	if err != nil || slag != "image/svg+xml" ||
		!strings.Contains(string(raatt), "<text>Katten</text></svg>") ||
		!strings.Contains(string(raatt), "data:image/jpeg;base64,") {
		t.Errorf("teikningi: %s %v %.200s", slag, err, raatt)
	}
	for n, vil := range map[string]string{"ute.png": "#c81e28",
		"ute.svg": "#c81e28", "tom.svg": "", "rusk.jpg": "",
		"finst-ikkje.png": ""} {
		l, err := LookAt(sti, n)
		s := l.Colour
		if s != vil || (err == nil) != (vil != "") {
			t.Errorf("%s: %q %v", n, s, err)
		}
	}
	if _, _, err := Thumb(sti, "rusk.jpg", 300); err == nil {
		t.Error("rusk vart eit bilete")
	}
}
