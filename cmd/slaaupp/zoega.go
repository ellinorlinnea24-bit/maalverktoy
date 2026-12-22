package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Zoëga: A Concise Dictionary of Old Icelandic (1910), norrønt til
// engelsk. Boki er fri; XML-en er sett upp av Classical Language
// Toolkit (MIT). Fila ligg utanfor git. Hent henne med
//
//	curl -o bøker/ordbok/zoega.xml --create-dirs <zoegaAdr>

const (
	zoegaStig = "bøker/ordbok/zoega.xml"
	zoegaAdr  = "https://raw.githubusercontent.com/clemsciences/" +
		"old_norse_dictionary_zoega/master/zoegas/dictionary.xml"
	// Rangen i matrisa; han er berre med naar han er kalla med namn.
	rangZoega  = 9
	zoegaDoeme = 6 // so mange døme per tyding; «ganga» hev hundrad
)

// zoegaOrd er ein artikkel, eller ein bolk (I, II) av ein artikkel.
type zoegaOrd struct {
	Ord      string
	Bolk     string // «I», «II»; tom naar artikkelen er udelt
	Slag     string // merkelappen i boki: «m.», «v.», «pron.»
	Hovud    []string
	Tydingar []Tyding
	Visar    string   // «sjaa» eit anna ord
	Medord   []string // uppslagsord som deler artikkelen
}

type zoegaBok struct {
	ord []zoegaOrd
	// form gjev artiklane ei form kann høyra til, den beste fyrst.
	form map[string][]zoegaTreff
}

type zoegaTreff struct {
	ord  int32
	rang uint8 // 0 er uppslagsordet sjølv; sjaa zoegaformer.go
}

var (
	zoegaEin  sync.Once
	zoegaLesi *zoegaBok
	zoegaFeil error
)

func finnZoega() (string, error) {
	if s := os.Getenv("SLAAUPP_ZOEGA"); s != "" {
		s = heimStig(s)
		if _, err := os.Stat(s); err != nil {
			return "", fmt.Errorf(
				"SLAAUPP_ZOEGA: %s finst ikkje", s)
		}
		return s, nil
	}
	if s, ok := finnOppover(zoegaStig); ok {
		return s, nil
	}
	return "", feilVantar("Zoëga", zoegaStig,
		"hent "+zoegaAdr+", eller set SLAAUPP_ZOEGA")
}

func hentZoega() (*zoegaBok, error) {
	zoegaEin.Do(func() {
		stig, err := finnZoega()
		if err != nil {
			zoegaFeil = err
			return
		}
		fil, err := os.Open(stig)
		if err != nil {
			zoegaFeil = err
			return
		}
		defer fil.Close()
		zoegaLesi, zoegaFeil = lesZoega(fil)
	})
	return zoegaLesi, zoegaFeil
}

// zoegaBit er ei lina i artikkelen: <m1> til <m5>.
type zoegaBit struct {
	tekst string   // heile lina, utan merke
	trn   []string // umsetjingane
	slag  []string // det som stend i <p>: m., v., gen.
	hovud string   // teksten fyre fyrste umsetjingi, utan <p>
	ref   string
	// mellom er teksten sidan siste umsetjingi. Stend det norrøne ord
	// der, er det neste ei umsetjing av *deim* og ikkje av ordet:
	// «guest»; ala gest, «to feed a guest».
	mellom string
	doeme  bool
}

// lesZoega les XML-en og byggjer formregisteret.
func lesZoega(inn io.Reader) (*zoegaBok, error) {
	b := &zoegaBok{form: map[string][]zoegaTreff{}}
	d := xml.NewDecoder(inn)
	// Fila er UTF-8, men segjer «utf8», som Go ikkje kjenner att.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) {
		return r, nil
	}
	var ord string
	// tome er uppslagsordi utan artikkel. Dei deler artikkelen med det
	// neste ordet: «eða, eðr», «úsnotr, … úsvinnr».
	var tome []string
	var bitar []zoegaBit
	var no *zoegaBit
	var stakk []string
	var trn strings.Builder
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("zoega: %w", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			n := t.Name.Local
			stakk = append(stakk, n)
			switch {
			case n == "entry":
				ord, bitar = "", nil
				for _, a := range t.Attr {
					if a.Name.Local == "word" {
						ord = strings.TrimSpace(a.Value)
					}
				}
			case len(n) == 2 && n[0] == 'm':
				bitar = append(bitar, zoegaBit{})
				no = &bitar[len(bitar)-1]
			case n == "trn":
				trn.Reset()
			}
		case xml.CharData:
			if no == nil {
				continue
			}
			s := string(t)
			no.tekst += s
			switch inst := stakk[len(stakk)-1]; inst {
			case "trn":
				trn.WriteString(s)
			case "p":
				no.slag = append(no.slag, strings.TrimSpace(s))
			case "ref":
				no.ref = strings.TrimSpace(s)
				no.hovud += s
			default:
				if len(no.trn) == 0 {
					no.hovud += s
				} else {
					no.mellom += s
				}
			}
		case xml.EndElement:
			n := t.Name.Local
			stakk = stakk[:len(stakk)-1]
			switch {
			case n == "trn" && no != nil:
				if harBokstav(utanParentes(no.mellom)) {
					no.doeme = true
				}
				no.mellom = ""
				s := reinZoega(trn.String())
				if s != "" && !no.doeme {
					no.trn = append(no.trn, s)
				}
			case len(n) == 2 && n[0] == 'm':
				no = nil
			case n == "entry" && ord != "":
				nye := zoegaArtikkel(ord, bitar)
				if len(nye) == 0 {
					tome = append(tome, ord)
					continue
				}
				for i := range nye {
					nye[i].Medord = tome
				}
				tome = nil
				b.ord = append(b.ord, nye...)
			}
		}
	}
	b.registrer()
	return b, nil
}

func harBokstav(s string) bool {
	return strings.IndexFunc(s, unicode.IsLetter) >= 0
}

// utanParentes tek burt parentesane, òg ein som ikkje er lukka enno.
func utanParentes(s string) string {
	return zoegaInni.ReplaceAllString(s, "")
}

func reinZoega(s string) string {
	return strings.Trim(strings.Join(strings.Fields(s), " "), " ;,.")
}

var (
	zoegaRomar = regexp.MustCompile(`^\s*(I{1,3}|IV|VI{0,3})\)\s*`)
	zoegaNr    = regexp.MustCompile(`^\s*([0-9]{1,2})\)\s*`)
	zoegaInni  = regexp.MustCompile(`\([^)]*(\)|$)|^[^(]*\)`)
	zoegaPar   = regexp.MustCompile(`^\s*\(([^)]*)\)`)
)

// zoegaArtikkel deler artikkelen i bolkane sine, og bolkane i
// tydingar. Linor utan nummer er bruksdøme til tydingi yver.
func zoegaArtikkel(ord string, bitar []zoegaBit) []zoegaOrd {
	var ut []zoegaOrd
	no := zoegaOrd{Ord: ord}
	legg := func() {
		if len(no.Tydingar) > 0 || no.Visar != "" {
			ut = append(ut, no)
		}
	}
	for _, b := range bitar {
		hovud := b.hovud
		if m := zoegaRomar.FindStringSubmatch(hovud); m != nil {
			legg()
			no = zoegaOrd{Ord: ord, Bolk: m[1]}
			hovud = hovud[len(m[0]):]
		}
		if no.Hovud == nil {
			if m := zoegaPar.FindStringSubmatch(hovud); m != nil &&
				len(no.Tydingar) == 0 {
				no.Hovud = hovudformer(ord, m[1])
			}
		}
		if no.Slag == "" {
			no.Slag = zoegaSlag(b.slag)
		}
		if b.ref != "" && no.Visar == "" && len(b.trn) == 0 {
			no.Visar = b.ref
		}
		if len(b.trn) == 0 {
			continue
		}
		nr := zoegaNr.FindStringSubmatch(hovud)
		if nr == nil && len(no.Tydingar) > 0 {
			sist := &no.Tydingar[len(no.Tydingar)-1]
			if len(sist.Doeme) < zoegaDoeme {
				sist.Doeme = append(sist.Doeme, reinZoega(
					strings.ReplaceAll(b.tekst, "~", ord)))
			}
			continue
		}
		ty := Tyding{Tekst: strings.Join(b.trn, "; "), Kjelde: "Zoëga"}
		if nr != nil {
			ty.Nr = nr[1]
		}
		no.Tydingar = append(no.Tydingar, ty)
	}
	legg()
	return ut
}

// zoegaSlag er den fyrste merkelappen som er ei ordklassa; «pl.» og
// «gen.» stend ofte fyre henne, inne i parentesen.
func zoegaSlag(slag []string) string {
	for _, s := range slag {
		switch s {
		case "m.", "f.", "n.", "a.", "v.", "adv.", "pp.", "pr. p.",
			"prep.", "conj.", "interj.":
			return s
		case "v. refl.":
			return "v."
		}
		if strings.HasSuffix(s, "pron.") ||
			strings.HasSuffix(s, "numb.") {
			return s
		}
	}
	return ""
}

func (z zoegaOrd) klassa() (ordklassa, string) {
	switch z.Slag {
	case "m.":
		return klasseNamnord, "hankjøn"
	case "f.":
		return klasseNamnord, "hokjøn"
	case "n.":
		return klasseNamnord, "inkjekjøn"
	case "v.":
		return klasseGjerningord, ""
	case "a.", "pp.", "pr. p.":
		return klasseKjenneord, ""
	}
	// «pers. pron.» og «card. numb.» hev slaget i siste ordet.
	f := strings.Fields(z.Slag)
	if len(f) == 0 {
		return klasseUkjend, ""
	}
	return lesKlassa(f[len(f)-1]), ""
}

// finn gjev artiklane ordet kann høyra til, den beste fyrst.
func (b *zoegaBok) finn(ord string) []zoegaOrd {
	treff := b.treff(ord)
	sort.SliceStable(treff, func(i, j int) bool {
		return treff[i].rang < treff[j].rang
	})
	var ut []zoegaOrd
	sett := map[int32]bool{}
	for _, t := range treff {
		// Er formi eit uppslagsord eller ei prenta hovudform, er dei
		// utrekna formene av andre ord berre slumpetreff.
		if t.rang > treff[0].rang && t.rang >= rangRekna {
			break
		}
		if !sett[t.ord] {
			sett[t.ord] = true
			ut = append(ut, b.ord[t.ord])
		}
	}
	return ut
}

func sokZoega(_ context.Context, ord string) (Svar, error) {
	b, err := hentZoega()
	if err != nil {
		return Svar{}, err
	}
	var svar Svar
	for _, z := range b.finn(ord) {
		klassa, kjoen := z.klassa()
		yver := z.Ord
		if z.Bolk != "" {
			yver += " " + z.Bolk
		}
		if z.Slag != "" {
			yver += " · " + z.Slag
		}
		bolk := Bolk{Yverskrift: yver}
		u := nyttUppslag("norrønt", "Zoëga", z.Ord, klassa, rangZoega)
		u.Kjoen = kjoen
		for _, t := range z.Tydingar {
			lina := t.Tekst
			if t.Nr != "" {
				lina = t.Nr + ". " + lina
			}
			bolk.Linor = append(bolk.Linor, lina)
			u.Tydingar = append(u.Tydingar, t)
		}
		if len(z.Tydingar) == 0 {
			bolk.Linor = append(bolk.Linor, "sjaa "+z.Visar)
			u.Tydingar = []Tyding{{Tekst: "sjaa " + z.Visar,
				Kjelde: "Zoëga"}}
		}
		svar.Bolkar = append(svar.Bolkar, bolk)
		svar.Uppslag = append(svar.Uppslag, *u)
		if !strings.EqualFold(z.Ord, ord) {
			svar.Grunnformer = append(svar.Grunnformer, z.Ord)
		}
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

// varmZoega les boki fyrr nokon spyr, so det fyrste uppslaget ikkje
// ventar paa henne. Vantar fila, segjer sokZoega det naar nokon spyr.
func varmZoega() {
	if _, err := finnZoega(); err == nil {
		_, _ = hentZoega()
	}
}
