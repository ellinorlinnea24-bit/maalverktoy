package epub

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// sida er ei kvit sida med svarte flekker.
func sida(b, h int, spots ...image.Rectangle) string {
	m := image.NewGray(image.Rect(0, 0, b, h))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	for _, r := range spots {
		for y := r.Min.Y * h / 100; y < r.Max.Y*h/100; y++ {
			for x := r.Min.X * b / 100; x < r.Max.X*b/100; x++ {
				m.SetGray(x, y, color.Gray{})
			}
		}
	}
	var out bytes.Buffer
	png.Encode(&out, m)
	return out.String()
}

func TestCoverCopy(t *testing.T) {
	cover := sida(400, 600, image.Rect(20, 20, 80, 30))
	for name, c := range map[string]struct {
		picture string
		blocks  int
	}{
		"same i annan storleik": {
			sida(300, 451, image.Rect(20, 20, 80, 30)), 1},
		"tittelbladet": {
			sida(400, 600, image.Rect(30, 25, 70, 32),
				image.Rect(40, 80, 60, 82)), 2},
		"ei tom sida": {sida(400, 600), 2},
		"onnor form": {
			sida(600, 400, image.Rect(20, 20, 80, 30)), 2},
	} {
		b := oppdikta(t, huset+`<meta name="cover" content="c.png"/>`+
			`</metadata><manifest><item id="c" href="c.png" `+
			`media-type="image/png"/></manifest><metadata>`,
			[2]string{"a.xhtml", "<html><body><p>" +
				"<img src=\"p.png\"/></p><p>Ho gjekk.</p>"},
			[2]string{"c.png", cover},
			[2]string{"p.png", c.picture})
		if b.Cover == nil {
			t.Fatal("ikkje noko umslag")
		}
		if n := len(b.Kapittel[0].Blokker); n != c.blocks {
			t.Errorf("%s: %d blokker", name, n)
		}
	}
}
