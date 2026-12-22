package epub

import (
	"regexp"
	"strings"

	"aasen/internal/bok"
)

// Tvimaalte dikt. Boki prentar nokre strofer paa det eine maalet og so
// dei same strofene paa det andre: 1 2 | 1 2 | 3 4 5 | 3 4 5. Her vert
// kvar strofe sett i hop med umsetjingi si.

// Bit er eit stykke av eit tvimaalt kapittel: anten vanleg sats, eller
// eit strofepar.
type Bit struct {
	Blokker []*bok.Blokk
	Par     *Par
}

// Par er ei strofe paa tvo maal.
type Par struct {
	Nr   string
	Side [2]Strofe
}

// Strofe er den eine sida av paret.
type Strofe struct {
	Nr    string
	Maal  string
	liner []*bok.Blokk
	tekst string
	sats  []*bok.Blokk // strofa slik ho stend i den vanlege satsen
}

const (
	parMinst = 4 // færre par enn dette er eit slumpetreff
)

var erStrofenummer = regexp.MustCompile(`^[0-9]{1,3}\.?$`)

// parvis gjev kapitlet i par, og dei tvo maali; nil naar kapitlet ikkje
// er tvimaalt.
func parvis(bb []*blokk, vers map[string]bool) ([]Bit, [2]string) {
	var ut []Bit
	var bolk []*Strofe // strofene sidan siste vanlege blokk
	par, laus := 0, 0
	slepp := func() {
		b, p, l := parSaman(bolk)
		ut, par, laus = append(ut, b...), par+p, laus+l
		bolk = nil
	}
	var no *Strofe
	for _, b := range bb {
		t := rein(b.tekst.String())
		if len(b.alle) == 0 {
			continue
		}
		erVers := b.slag == "p" && vers[b.klasse]
		switch {
		case b.ut != nil && b.slag == "p" &&
			erStrofenummer.MatchString(t):
			no = &Strofe{Nr: strings.TrimSuffix(t, "."),
				sats: []*bok.Blokk{b.ut}}
			bolk = append(bolk, no)
		case erVers && no != nil:
			no.liner = append(no.liner, b.ut)
			no.tekst += t + "\n"
			no.sats = append(no.sats, b.ut)
		default:
			slepp()
			no = nil
			ut = append(ut, Bit{Blokker: b.alle})
		}
	}
	slepp()
	if par < parMinst || laus*10 > par {
		return nil, [2]string{}
	}
	var maal [2]string
	for i := range maal {
		var t strings.Builder
		for _, b := range ut {
			if b.Par != nil {
				t.WriteString(b.Par.Side[i].tekst)
			}
		}
		maal[i] = GjetMaal(t.String())
	}
	// Tvo dikt etter kvarandre tel òg 1 2 3 1 2 3. Berre ulike maal
	// gjer det til ei umsetjing.
	if maal[0] == "" || maal[1] == "" || maal[0] == maal[1] {
		return nil, [2]string{}
	}
	for _, b := range ut {
		if b.Par != nil {
			b.Par.merk(maal)
		}
	}
	return ut, maal
}

// Id er id-en til den fyrste blokki i paret.
func (p *Par) Id() string { return p.Side[0].sats[0].Id }

// merk segjer kvar blokk i paret kva strofa og kva maal ho høyrer til.
func (p *Par) merk(maal [2]string) {
	for i := range p.Side {
		s := &p.Side[i]
		s.Maal = maal[i]
		for j, b := range s.sats {
			b.Par, b.Maal = p.Nr, maal[i]
			b.Fyrst = false // strofone er skilde aat av pari
			if j == 0 {
				b.Slag, b.Nivaa = bok.Yverskrift, 4
			}
		}
	}
}

// parSaman set strofene i par. Eit løp er so langt som det er fraa eit
// nummer til det same nummeret kjem att; daa svarar strofe k i løpet
// til strofe k i det neste. Plassen avgjer og ikkje nummeret, so eit
// prentefeil i eit nummer ikkje riv sund paret.
func parSaman(s []*Strofe) (ut []Bit, par, laus int) {
	for i := 0; i < len(s); {
		n := 0
		for j := i + 1; j < len(s); j++ {
			if s[j].Nr == s[i].Nr {
				n = j - i
				break
			}
		}
		if n == 0 || i+2*n > len(s) || !likt(s[i:i+n], s[i+n:i+2*n]) {
			ut = append(ut, Bit{Blokker: s[i].sats})
			laus++
			i++
			continue
		}
		for k := i; k < i+n; k++ {
			ut = append(ut, Bit{Par: &Par{Nr: s[k].Nr,
				Side: [2]Strofe{*s[k], *s[k+n]}}})
			par++
		}
		i += 2 * n
	}
	return ut, par, laus
}

// likt segjer um minst helvti av nummeri i dei tvo løpi er dei same.
func likt(a, b []*Strofe) bool {
	n := 0
	for i := range a {
		if a[i].Nr == b[i].Nr {
			n++
		}
	}
	return n*2 >= len(a)
}
