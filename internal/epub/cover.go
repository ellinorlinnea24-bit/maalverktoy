package epub

// Umslaget: biletet utanpaa boki. Pakka segjer kva bilete det er. Gjer ho
// ikkje det, er det biletet boki opnar med.

import (
	"strings"

	"aasen/internal/bok"
)

const (
	minstCover = 160 // pikslar; mindre er eit merke fraa forlaget
	coverord   = 3   // «Omslag»: so faa ord er namnet paa sida
)

// cover er biletet pakka peikar ut, eller nil: fyrst det EPUB 3 merkjer,
// so det EPUB 2 gjer. Eldre program skriv stundom stigen for id-en.
func (p pakke) cover(ark *arkiv, mappe string) *bok.Picture {
	for _, e := range p.Manifest {
		if har(e.Eigen, "cover-image") {
			if b := ark.cover(fullSti(mappe, e.Href)); b != nil {
				return b
			}
		}
	}
	for _, m := range p.Meta.Meta {
		if m.Namn != "cover" || m.Innhald == "" {
			continue
		}
		for _, e := range p.Manifest {
			if e.Id != m.Innhald && e.Href != m.Innhald {
				continue
			}
			if b := ark.cover(fullSti(mappe, e.Href)); b != nil {
				return b
			}
		}
	}
	return nil
}

// cover er biletet paa stigen. Arket tek formi av det, so maalet lyt
// vera kjent.
func (a *arkiv) cover(sti string) *bok.Picture {
	b := a.paaStig(sti)
	if b == nil || b.Width < minstCover || b.Height < minstCover {
		return nil
	}
	ut := *b
	return &ut
}

// fyrstebilete er biletet paa ei sida som ikkje hev anna. Eit umslag er
// høgre enn det er breitt; det skil det fraa merket til forlaget.
func fyrstebilete(bb []*bok.Blokk) *bok.Picture {
	if len(bb) != 1 || bb[0].Picture == nil {
		return nil
	}
	b := bb[0].Picture
	if b.Width < minstCover || b.Height <= b.Width {
		return nil
	}
	return b
}

// framside er biletet boki opnar med, naar fili segjer at det er
// umslaget: det stend øvst paa tittelbladet i staden for paa si eigi sida.
func framside(bb []*bok.Blokk) *bok.Picture {
	if len(bb) == 0 || bb[0].Picture == nil ||
		!strings.Contains(strings.ToLower(bb[0].Picture.Src), "cover") {
		return nil
	}
	return fyrstebilete(bb[:1])
}

// erCover segjer um kapitlet er umslaget sjølv: biletet, og i det høgste
// namnet paa sida.
func (k *Kapittel) erCover(b *bok.Picture) bool {
	if b == nil || len(strings.Fields(k.Tekst)) > coverord {
		return false
	}
	bilete := 0
	for _, bl := range k.Blokker {
		if bl.Picture != nil && bl.Picture.Src == b.Src {
			bilete++
		} else if bl.Picture != nil || bl.Slag == bok.Tabell {
			return false
		}
	}
	return bilete == 1
}

// Coverblokk er id-en til blokka med biletet i.
func (k *Kapittel) Coverblokk() string {
	for _, bl := range k.Blokker {
		if bl.Picture != nil {
			return bl.Id
		}
	}
	return ""
}
