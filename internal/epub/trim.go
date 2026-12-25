package epub

// Skanna umslag hev stundom ei tunn rand langs kanten som ikkje høyrer til
// biletet: nokre kvite linor under, eller éi graa rundt. Ho vert skori
// burt. Ei breidare rame er det nokon som hev teikna, og ho stend.

import (
	"bytes"
	"image"
	"image/jpeg"
)

const (
	storstRand = 100 // randi er i det høgste 1/100 av høgdi eller breiddi
	heileRandi = 25  // alle rendene i hop er i det høgste 1/25
	randlik    = 26  // so mykje kann ein farge skilja, av 255
)

// kant er linone i eit bilete, talde inn fraa ei av dei fire sidone.
type kant struct {
	b     image.Image
	side  int // 0 øvst, 1 nedst, 2 vinstre, 3 høgre
	djupn int // kor mange linor det er
	lengd int
	farge [3]int // av den ytste lina
}

func nyKant(b image.Image, side int) kant {
	m := b.Bounds()
	k := kant{b: b, side: side, djupn: m.Dy(), lengd: m.Dx()}
	if side > 1 {
		k.djupn, k.lengd = k.lengd, k.djupn
	}
	k.farge = k.snitt(0)
	return k
}

func (k kant) punkt(line, j int) [3]int {
	m := k.b.Bounds()
	x, y := m.Min.X+j, m.Min.Y+line
	switch k.side {
	case 1:
		y = m.Max.Y - 1 - line
	case 2:
		x, y = m.Min.X+line, m.Min.Y+j
	case 3:
		x, y = m.Max.X-1-line, m.Min.Y+j
	}
	r, g, b, _ := k.b.At(x, y).RGBA()
	return [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
}

// lik er kor stor deil av lina som hev fargen til den ytste.
func (k kant) lik(line int) float64 {
	n := 0
	for j := range k.lengd {
		if ulik(k.punkt(line, j), k.farge) < randlik {
			n++
		}
	}
	return float64(n) / float64(max(1, k.lengd))
}

// rand er kor mange linor som skal burt: dei slette, dei som er
// halvvegs yver i biletet, og éi til, der fargane er blanda. Biletet lyt
// taka til braatt; elles er det bakgrunnen som gjeng ut i kanten.
func (k kant) rand() int {
	mest := max(1, k.djupn/storstRand)
	if k.djupn < minstCover {
		return 0
	}
	n := 0
	for n <= mest && k.lik(n) > 0.93 {
		n++
	}
	if n == 0 || n > mest || k.lik(n+3) > 0.5 {
		return 0
	}
	for k.lik(n) > 0.4 {
		n++
	}
	return n + 1
}

// strek leitar innanfor ei rand etter ei hårfin line tvert yver, slik
// skannaren set att, og gjev lina bak henne; elles n.
func (k kant) strek(n int) int {
	ut := n
	for i := n + 3; i < k.djupn/heileRandi; i++ {
		fyrr, her, etter := k.snitt(i-3), k.snitt(i), k.snitt(i+3)
		if ulik(fyrr, etter) < 8 && ulik(her, fyrr) > 15 &&
			ulik(her, etter) > 15 {
			ut = i + 2 // éi til, der fargane er blanda
		}
	}
	return ut
}

// snitt er midfargen paa lina.
func (k kant) snitt(line int) (ut [3]int) {
	for j := range k.lengd {
		for i, v := range k.punkt(line, j) {
			ut[i] += v
		}
	}
	for i := range ut {
		ut[i] /= max(1, k.lengd)
	}
	return ut
}

func ulik(a, b [3]int) (ut int) {
	for i := range a {
		ut = max(ut, a[i]-b[i], b[i]-a[i])
	}
	return ut
}

// trim er den luten av biletet som er innanfor den ytste randi.
func trim(b image.Image, strek bool) image.Rectangle {
	var n [4]int
	for i := range n {
		k := nyKant(b, i)
		n[i] = k.rand()
		if strek && n[i] > 0 {
			n[i] = k.strek(n[i])
		}
	}
	m := b.Bounds()
	return image.Rect(m.Min.X+n[2], m.Min.Y+n[0], m.Max.X-n[3],
		m.Max.Y-n[1])
}

// skore er biletet utan randi. Det deler pikslane med det gamle. Under ei
// rand kann det liggja ei til, so det gjeng um att til det er reint, men
// aldri lenger inn enn 1/heileRandi.
func skore(b image.Image) image.Image {
	heilt := b.Bounds()
	inst := heilt.Inset(0)
	inst.Min = inst.Min.Add(heilt.Size().Div(heileRandi))
	inst.Max = inst.Max.Sub(heilt.Size().Div(heileRandi))
	for strek := true; ; strek = false {
		d, ok := b.(interface {
			SubImage(image.Rectangle) image.Image
		})
		m := trim(b, strek)
		if !ok || m == b.Bounds() || !inst.In(m) {
			return b
		}
		b = d.SubImage(m)
	}
}

// Front er umslaget i full storleik, utan randi.
func Front(sti, namn string) ([]byte, string, error) {
	raatt, slag, err := OpnaBilete(sti, namn)
	if err != nil || slag == "image/svg+xml" {
		return raatt, slag, err
	}
	b, err := pakkUt(raatt)
	if err != nil {
		return nil, "", err
	}
	s := skore(b)
	if s.Bounds() == b.Bounds() {
		return raatt, slag, nil
	}
	var ut bytes.Buffer
	err = jpeg.Encode(&ut, krymp(s, s.Bounds().Dx(), s.Bounds().Dy()),
		&jpeg.Options{Quality: 92})
	return ut.Bytes(), "image/jpeg", err
}
