package main

// Umslagi paa hylla. Kvar hylle hev éi bok med framsida ut, den ein sist
// las, og dei andre stend med ryggen til, i fargen aat sitt eige umslag.
// I visingi «covers» stend alle med framsida ut. Bøker utan umslag fær eit
// av klæde, i fargen aat ryggen.

import (
	"fmt"
	"html/template"
	"math"
	"net/http"
	"strconv"
	"strings"

	"aasen/internal/epub"
)

// front er biletet utanpaa boki, i den storleiken hylla treng.
type front struct {
	Src           string
	Width, Height int
}

func (f front) Ratio() float64 {
	return float64(f.Width) / float64(f.Height)
}

// thumbhogd er tvo gonger det største hylla syner (.bokrygg, --h).
const thumbhogd = 424

type thumb struct {
	raatt []byte
	slag  string
}

// krympegong: aa pakka ut eit stort bilete tek mykje minne, so det gjeng
// for seg tvo um gongen.
var krympegong = make(chan struct{}, 2)

// thumb er det vesle umslaget; det vert laga fyrste gongen nokon spyr.
func (e *eigaBok) lagThumb(src string) (*thumb, error) {
	if t := e.thumb.Load(); t != nil {
		return t, nil
	}
	krympegong <- struct{}{}
	defer func() { <-krympegong }()
	if t := e.thumb.Load(); t != nil {
		return t, nil
	}
	raatt, slag, err := epub.Thumb(e.fil.Stig, src, thumbhogd)
	if err != nil {
		return nil, err
	}
	t := &thumb{raatt, slag}
	e.thumb.Store(t)
	return t, nil
}

// skoreveg er adressa til eit bilete me hev skore til sjølve. Utgaava av
// tolken er med, so nettlesaren ikkje syner det han gøymde fraa fyrr.
func skoreveg(id, slag string) string {
	return fmt.Sprintf("/bok/%s/%s?v=%d", id, slag, epub.Versjon)
}

func (b *Bibliotek) thumbrute(mux *http.ServeMux) {
	mux.HandleFunc("GET /bok/{id}/thumb", func(w http.ResponseWriter,
		r *http.Request) {
		id := r.PathValue("id")
		o := b.egne.syn(id)
		if o == nil || o.Hovud.Cover == nil {
			http.NotFound(w, r)
			return
		}
		t, err := b.egne.etter[id].lagThumb(o.Hovud.Cover.Src)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		sendBilete(w, t.raatt, t.slag)
	})
	// Umslaget i full storleik, naar det hev ei rand som skal burt.
	mux.HandleFunc("GET /bok/{id}/front", func(w http.ResponseWriter,
		r *http.Request) {
		id := r.PathValue("id")
		o := b.egne.syn(id)
		if o == nil || o.Hovud.Cover == nil {
			http.NotFound(w, r)
			return
		}
		krympegong <- struct{}{}
		defer func() { <-krympegong }()
		raatt, slag, err := epub.Front(b.egne.etter[id].fil.Stig,
			o.Hovud.Cover.Src)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		sendBilete(w, raatt, slag)
	})
}

// ---- Fargen ---------------------------------------------------------

// Skrifti paa ein rygg er ljos eller mørk, og skal skilja seg fraa fargen
// so mykje at dei smaa namni vert lesne.
const (
	ljosSkrift = "#f4f1ea"
	mørkSkrift = "#1a1714"
	minstSkil  = 5.0
)

// fargeverdi les «#rrggbb».
func fargeverdi(s string) (c [3]float64, ok bool) {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 {
		return c, false
	}
	return [3]float64{float64(n >> 16), float64(n >> 8 & 255),
		float64(n & 255)}, true
}

// ljosleik er luminansen etter WCAG.
func ljosleik(c [3]float64) float64 {
	var l [3]float64
	for i, v := range c {
		if v /= 255; v <= 0.04045 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func skilnad(a, b [3]float64) float64 {
	x, y := ljosleik(a)+0.05, ljosleik(b)+0.05
	return max(x, y) / min(x, y)
}

// ryggdrakt er fargen ryggen fær av umslaget, og um skrifti lyt vera
// mørk. Ein farge midt imillom vert gjord litt mørkare eller ljosare.
func ryggdrakt(farge string) (ut string, pale bool) {
	c, ok := fargeverdi(farge)
	if !ok {
		return "", false
	}
	ljos, _ := fargeverdi(ljosSkrift)
	mørk, _ := fargeverdi(mørkSkrift)
	pale = skilnad(c, mørk) > skilnad(c, ljos)
	skrift, mot := ljos, 0.0
	if pale {
		skrift, mot = mørk, 255
	}
	for skilnad(c, skrift) < minstSkil {
		for i := range c {
			c[i] += (mot - c[i]) * 0.05
		}
	}
	return hexfarge(c), pale
}

// Drakt er fargen aat ryggen naar han kjem av umslaget; elles gjeld
// klassen (Fargeklasse).
func (bk *hyllebok) Drakt() template.CSS {
	if bk.Colour == "" {
		return ""
	}
	return template.CSS("--f:" + bk.Colour + ";")
}

func (bk *hyllebok) Fargeklasse() string {
	if bk.Pale {
		return "pale"
	}
	return "f" + strconv.Itoa(bk.Farge)
}

// Paa hylla er bøkene bundne i klæde med gull paa. Gullet er ljost, so
// klædet vert so djupt av fargen aat boki at det syner. Bleike bøker
// vert berre varmare, og held den mørke skrifti.
const (
	gull      = "#ddbf7c" // det mørkaste gullet i stil.css, --gilt
	minstGull = 7.6
)

// klassefargar er .f0 til .f6 i bibliotek.css.
var klassefargar = [...]string{"#5b2f2a", "#3d4a3a", "#2f4054", "#6b5230",
	"#4a3a4d", "#39504f", "#2b3a67"}

// binding er klædet som høver til fargen.
func binding(farge string, pale bool) string {
	c, ok := fargeverdi(farge)
	if !ok {
		return farge
	}
	if pale {
		mørk, _ := fargeverdi(mørkSkrift)
		c = [3]float64{c[0] * 0.95, c[1] * 0.91, c[2] * 0.82}
		for skilnad(c, mørk) < minstGull {
			for i := range c {
				c[i] += (255 - c[i]) * 0.05
			}
		}
		return hexfarge(c)
	}
	g, _ := fargeverdi(gull)
	for i, v := range [3]float64{70, 42, 20} {
		c[i] += (v - c[i]) * 0.1
	}
	for skilnad(c, g) < minstGull {
		for i := range c {
			c[i] *= 0.96
		}
	}
	return hexfarge(c)
}

func hexfarge(c [3]float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(c[0]+0.5), int(c[1]+0.5),
		int(c[2]+0.5))
}

// Binding er fargen boki hev paa hylla.
func (bk *hyllebok) Binding() template.CSS {
	farge := bk.Colour
	if farge == "" {
		farge = klassefargar[bk.Farge%len(klassefargar)]
	}
	return template.CSS("--f:" + binding(farge, bk.Pale) + ";")
}

// ---- Klædet ---------------------------------------------------------

// cloth er tittelen paa eit umslag av klæde. Grad er luten av høgdi, so
// han høver i alle storleikar.
type cloth struct {
	Tittel []string
	Grad   float64
}

// clothTittel set tittelen i den største graden som gjeng inn i rom ×
// hogd, naar umslaget er heile pikslar høgt.
func clothTittel(s string, stor int, rom, hogd, heile float64) cloth {
	ord := strings.Fields(ryggtittel(s))
	for g := stor; ; g-- {
		l := linor(ord, rom/float64(g))
		if g <= 6 || lengst(l, g) <= rom &&
			float64(len(l)*g)*1.1 <= hogd {
			return cloth{l, float64(g) / heile}
		}
	}
}

// Umslaget er 0,66 so breidt som det er høgt (.cloth). Rommet er det som
// er att innanfor ramma.
func (bk *hyllebok) Cloth() cloth {
	return clothTittel(bk.Tittel, 19, 86, 88, 176)
}

// ClothSmall er det same paa korti under «Sist lese», utan namnet.
func (bk *hyllebok) ClothSmall() cloth {
	return clothTittel(bk.Tittel, 14, 50, 86, 104)
}

// ---- Kven som stend med framsida ut ---------------------------------

// Vist er versjonen lenkja gjeng til: den ein er i, elles hovudversjonen.
func (r *hyllerad) Vist() *hyllebok {
	if r.Lesi != nil {
		return r.Lesi
	}
	return r.hyllebok
}

// opna vender framsida ut paa den boki ein sist las paa hylla. Er ingen
// lesen, er det den fyrste med umslag. Ho stend fremst, so ho er framme
// paa telefonen òg; er det berre éi hylle, er det rekkjefylgja som gjeld,
// og daa stend ho der ho er.
func (g *hyllegruppe) opna() {
	vald, lesen := 0, false
	for i, r := range g.Bøker {
		switch s := g.Bøker[vald]; {
		case r.Stad != nil:
			if !lesen || r.Stad.Tid.After(s.Stad.Tid) {
				vald, lesen = i, true
			}
		case !lesen && s.Vist().Front == nil && r.Vist().Front != nil:
			vald = i
		}
	}
	r := g.Bøker[vald]
	r.Framme = true
	if g.Namn != "" {
		copy(g.Bøker[1:vald+1], g.Bøker[:vald])
		g.Bøker[0] = r
	}
}
