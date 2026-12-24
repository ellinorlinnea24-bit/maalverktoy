package epub

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// prikkut er eit bilete utan ein slett kant.
func prikkut(b, h int) *image.RGBA {
	r := rand.New(rand.NewSource(2))
	m := image.NewRGBA(image.Rect(0, 0, b, h))
	for i := range b * h {
		m.Set(i%b, i/b, color.RGBA{uint8(r.Intn(256)), 200, 20, 255})
	}
	return m
}

// maal maalar linone fraa og med y0 til y1, og let kvar femte prikk vera
// naar dei skal vera halvvegs yver i biletet.
func maal(m *image.RGBA, r image.Rectangle, c color.RGBA, kvar int) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if kvar == 0 || x%kvar != 0 {
				m.Set(x, y, c)
			}
		}
	}
}

func TestTrim(t *testing.T) {
	kvit := color.RGBA{254, 253, 254, 255}
	graa := color.RGBA{140, 141, 142, 255}
	for namn, p := range map[string]struct {
		teikn func(*image.RGBA)
		vil   image.Rectangle
	}{
		"heilt": {func(m *image.RGBA) {}, image.Rect(0, 0, 400, 600)},
		"kvit rand nedst": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 595, 400, 600), kvit, 0)
		}, image.Rect(0, 0, 400, 594)},
		"halvvegs": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 596, 400, 600), kvit, 0)
			maal(m, image.Rect(0, 595, 400, 596), kvit, 3)
		}, image.Rect(0, 0, 400, 594)},
		"graa strek rundt": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 0, 400, 1), graa, 0)
			maal(m, image.Rect(0, 599, 400, 600), graa, 0)
			maal(m, image.Rect(0, 0, 1, 600), graa, 0)
			maal(m, image.Rect(399, 0, 400, 600), graa, 0)
		}, image.Rect(2, 2, 398, 598)},
		"kvit rand og ein strek innanfor": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 595, 400, 600), kvit, 0)
			maal(m, image.Rect(0, 580, 400, 582), kvit, 0)
		}, image.Rect(0, 0, 400, 579)},
		"tvo render": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 596, 400, 600), kvit, 0)
			maal(m, image.Rect(0, 592, 400, 596), graa, 0)
		}, image.Rect(0, 0, 400, 591)},
		"strek utan rand": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 580, 400, 582), kvit, 0)
		}, image.Rect(0, 0, 400, 600)},
		"teikna rame": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 0, 400, 18), kvit, 0)
			maal(m, image.Rect(0, 582, 400, 600), kvit, 0)
		}, image.Rect(0, 0, 400, 600)},
		"kvit bakgrunn": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 0, 400, 600), kvit, 0)
		}, image.Rect(0, 0, 400, 600)},
		"bakgrunn med skrift tett attmed": {func(m *image.RGBA) {
			maal(m, image.Rect(0, 0, 400, 600), kvit, 0)
			maal(m, image.Rect(100, 3, 200, 60), graa, 0)
		}, image.Rect(0, 0, 400, 600)},
	} {
		m := prikkut(400, 600)
		p.teikn(m)
		if r := skore(m).Bounds(); r != p.vil {
			t.Errorf("%s: %v, vil hava %v", namn, r, p.vil)
		}
		// eit utsnitt byrjar ikkje i (0, 0)
		s := image.NewRGBA(image.Rect(0, 0, 420, 620))
		copyTil(s, m, image.Pt(20, 20))
		u := s.SubImage(image.Rect(20, 20, 420, 620))
		if r := skore(u).Bounds(); r != p.vil.Add(image.Pt(20, 20)) {
			t.Errorf("%s, flutt: %v", namn, r)
		}
	}
	if b := prikkut(90, 90); skore(b) != image.Image(b) {
		t.Error("eit lite bilete skal vera i fred")
	}
}

func copyTil(til, fraa *image.RGBA, p image.Point) {
	m := fraa.Bounds()
	for y := range m.Dy() {
		for x := range m.Dx() {
			til.Set(x+p.X, y+p.Y, fraa.At(x, y))
		}
	}
}
