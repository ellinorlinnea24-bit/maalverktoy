package epub

// Umslag til hylla: biletet i den storleiken hylla syner det, og fargen
// ryggen fær av det.

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"regexp"

	"golang.org/x/image/draw"
)

const storstPikslar = 80_000_000 // større bilete vert ikkje pakka ut

// reInnsett er eit foto sett inn i ei teikning, slik umslag i svg gjer
// det: teikningi er tittelen, og fotoet er mest alle bytane.
var reInnsett = regexp.MustCompile(
	`data:image/(?:jpeg|jpg|png|webp);base64,([A-Za-z0-9+/=\s]+)`)

func pakkUt(raatt []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(raatt))
	if err != nil {
		return nil, err
	}
	if c.Width*c.Height > storstPikslar {
		return nil, fmt.Errorf("%d × %d pikslar", c.Width, c.Height)
	}
	b, _, err := image.Decode(bytes.NewReader(raatt))
	return b, err
}

// krymp set biletet paa kvitt papir i den nye storleiken.
func krymp(b image.Image, br, h int) *image.RGBA {
	ut := image.NewRGBA(image.Rect(0, 0, max(1, br), max(1, h)))
	draw.Draw(ut, ut.Bounds(), image.White, image.Point{}, draw.Src)
	draw.BiLinear.Scale(ut, ut.Bounds(), b, b.Bounds(), draw.Over, nil)
	return ut
}

func smaaJpeg(raatt []byte, h int) ([]byte, error) {
	b, err := pakkUt(raatt)
	if err != nil {
		return nil, err
	}
	b = skore(b)
	m := b.Bounds()
	if m.Dy() > h {
		b = krymp(b, m.Dx()*h/m.Dy(), h)
	} else {
		b = krymp(b, m.Dx(), m.Dy())
	}
	var ut bytes.Buffer
	err = jpeg.Encode(&ut, b, &jpeg.Options{Quality: 84})
	return ut.Bytes(), err
}

// Thumb er biletet i boki, ikkje høgre enn h pikslar, og slaget. Ei
// teikning vert verande teikning, med smaa foto i seg.
func Thumb(sti, namn string, h int) ([]byte, string, error) {
	raatt, slag, err := OpnaBilete(sti, namn)
	if err != nil {
		return nil, "", err
	}
	if slag != "image/svg+xml" {
		ut, err := smaaJpeg(raatt, h)
		return ut, "image/jpeg", err
	}
	ut := reInnsett.ReplaceAllFunc(raatt, func(s []byte) []byte {
		foto, err := innsett(reInnsett.FindSubmatch(s)[1])
		if err != nil {
			return s
		}
		liten, err := smaaJpeg(foto, h)
		if err != nil || len(liten) > len(foto) {
			return s
		}
		return []byte("data:image/jpeg;base64," +
			base64.StdEncoding.EncodeToString(liten))
	})
	return ut, slag, nil
}

func innsett(b64 []byte) ([]byte, error) {
	b64 = bytes.Join(bytes.Fields(b64), nil)
	ut := make([]byte, base64.StdEncoding.DecodedLen(len(b64)))
	n, err := base64.StdEncoding.Decode(ut, b64)
	return ut[:n], err
}

// Look er det hylla treng aa vita um eit umslag.
type Look struct {
	// Colour er «#rrggbb»: fargen som fyller mest, der ein sterk farge
	// tel meir enn ein graa.
	Colour string
	// Width og Height er maalet naar randi er skori burt (trim.go), og
	// null naar det ikkje er noka rand.
	Width, Height int
}

func LookAt(sti, namn string) (ut Look, err error) {
	raatt, slag, err := OpnaBilete(sti, namn)
	if err != nil {
		return ut, err
	}
	if slag == "image/svg+xml" {
		m := reInnsett.FindSubmatch(raatt)
		if m == nil {
			return ut, fmt.Errorf("%s: ei teikning utan foto", namn)
		}
		if raatt, err = innsett(m[1]); err != nil {
			return ut, err
		}
	}
	b, err := pakkUt(raatt)
	if err != nil {
		return ut, err
	}
	s := skore(b)
	if m := s.Bounds(); m != b.Bounds() && slag != "image/svg+xml" {
		ut.Width, ut.Height = m.Dx(), m.Dy()
	}
	f := mestFarge(krymp(s, 24, 24))
	ut.Colour = fmt.Sprintf("#%02x%02x%02x", f.R, f.G, f.B)
	return ut, nil
}

func mestFarge(b *image.RGBA) color.RGBA {
	type sum struct{ vekt, r, g, b float64 }
	alle := map[[3]uint8]*sum{}
	var beste *sum
	for i := 0; i < len(b.Pix); i += 4 {
		p := b.Pix[i : i+3]
		k := [3]uint8{p[0] >> 5, p[1] >> 5, p[2] >> 5}
		s := alle[k]
		if s == nil {
			s = &sum{}
			alle[k] = s
		}
		hi := float64(max(p[0], p[1], p[2]))
		lo := float64(min(p[0], p[1], p[2]))
		v := 0.25 + (hi-lo)/255
		s.vekt += v
		s.r += v * float64(p[0])
		s.g += v * float64(p[1])
		s.b += v * float64(p[2])
		if beste == nil || s.vekt > beste.vekt {
			beste = s
		}
	}
	til := func(f float64) uint8 { return uint8(f/beste.vekt + 0.5) }
	return color.RGBA{til(beste.r), til(beste.g), til(beste.b), 255}
}
