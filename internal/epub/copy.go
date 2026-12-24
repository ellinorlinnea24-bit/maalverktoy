package epub

import (
	"image"
	"math"

	"aasen/internal/bok"
)

// dropCoverCopy tek burt umslaget naar boki opnar med det ein gong til,
// som eit anna bilete enn det pakka peikar ut.
func (b *Bok) dropCoverCopy(ark *arkiv) {
	if b.Cover == nil || len(b.Kapittel) == 0 {
		return
	}
	k := &b.Kapittel[0]
	if k.Cover || k.Bitar != nil || len(k.Blokker) < 2 {
		return
	}
	p := k.Blokker[0].Picture
	if k.Blokker[0].Slag != bok.Figure || p == nil ||
		p.Src == b.Cover.Src || !sameShape(p, b.Cover) {
		return
	}
	x, y := ark.small(p.Src), ark.small(b.Cover.Src)
	if x != nil && y != nil && likeness(x, y) > copyLikeness {
		k.setBlocks(k.Blokker[1:])
	}
}

const (
	copySide     = 48   // baae bileti vert krympte til so mange pikslar
	copyLikeness = 0.95 // og 1 er heilt like
)

// sameShape segjer um dei tvo skil mindre enn 1/30 i høve millom sidone.
func sameShape(a, b *bok.Picture) bool {
	x, y := a.Width*b.Height, b.Width*a.Height
	return x > 0 && y > 0 && 30*max(x-y, y-x) < x
}

// small er biletet med dette namnet, krympt, eller nil.
func (a *arkiv) small(name string) *image.RGBA {
	for path, n := range a.namn {
		if n != name {
			continue
		}
		raw, err := a.les(path)
		if err != nil {
			return nil
		}
		m, err := pakkUt(raw)
		if err != nil {
			return nil
		}
		return krymp(m, copySide, copySide)
	}
	return nil
}

// likeness er samsvaret millom mønstri i dei tvo bileti. Tvo kvite sidor
// med ulik tekst er mest like i snitt, men mønstri er det ikkje.
func likeness(a, b *image.RGBA) float64 {
	var n, x, y, xx, yy, xy float64
	for i := range a.Pix {
		if i%4 == 3 { // alt er tett
			continue
		}
		p, q := float64(a.Pix[i]), float64(b.Pix[i])
		n, x, y = n+1, x+p, y+q
		xx, yy, xy = xx+p*p, yy+q*q, xy+p*q
	}
	spread := (n*xx - x*x) * (n*yy - y*y)
	if spread <= 0 {
		return 0
	}
	return (n*xy - x*y) / math.Sqrt(spread)
}
