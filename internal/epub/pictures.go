package epub

// Bileti i ei EPUB vert verande i fili. Ei blokk ber berre namnet og
// storleiken, og OpnaBilete hentar sjølve biletet naar sida bed um det.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"maps"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// bileteslag er bileti ein nettlesar kann syna.
var bileteslag = map[string]string{".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".svg": "image/svg+xml", ".webp": "image/webp"}

const (
	minstBilete = 4        // pikslar; mindre er berre luft i satsen
	linebilete  = 80       // høgre enn dette stend biletet for seg sjølv
	storstBilet = 64 << 20 // byte
)

// arkiv er ei opna EPUB-fil.
type arkiv struct {
	filer map[string]*zip.File
	namn  map[string]string       // stigen til eit bilete -> namnet
	sett  map[string]*bok.Picture // bileti me alt hev maalt
	gøymt map[string]bool         // klassor stilarki gøymer
	// monospaced er klassone i skrivemaskinskrift (code.go).
	monospaced map[string]bool
}

func nyttArkiv(z *zip.Reader) *arkiv {
	a := &arkiv{filer: map[string]*zip.File{},
		namn: map[string]string{}, sett: map[string]*bok.Picture{}}
	tal := map[string]int{}
	for _, f := range z.File {
		a.filer[f.Name] = f
		if bileteslag[strings.ToLower(path.Ext(f.Name))] != "" {
			a.namn[f.Name] = path.Base(f.Name)
			tal[path.Base(f.Name)]++
		}
	}
	// Heiter tvo bilete likt, fær dei heile stigen til namn.
	for sti, n := range a.namn {
		if tal[n] > 1 {
			a.namn[sti] = strings.ReplaceAll(sti, "/", "~")
		}
	}
	return a
}

var (
	stilmerknad = regexp.MustCompile(`(?s)/\*.*?\*/`)
	stilregel   = regexp.MustCompile(`([^{}]*)\{([^{}]*)\}`)
	stilsyning  = regexp.MustCompile(`(?i)(?:^|[;\s])display\s*:\s*(\w+)`)
	stilklasse  = regexp.MustCompile(`^(?:img)?\.([\w-]+)$`)
)

// gøymde les stilarki etter klassor med «display: none». Sume forlag
// set same biletet tvo gonger, eitt for kvart slag lesar, og gøymer det
// eine. Reglar inni @media gjeld andre lesarar enn denne.
func (a *arkiv) gøymde() map[string]bool {
	if a.gøymt != nil {
		return a.gøymt
	}
	a.gøymt = map[string]bool{}
	for _, sti := range slices.Sorted(maps.Keys(a.filer)) {
		if !strings.EqualFold(path.Ext(sti), ".css") {
			continue
		}
		raatt, _ := a.les(sti)
		css := stilmerknad.ReplaceAllString(string(raatt), "")
		css = utanMedia(css)
		for _, r := range stilregel.FindAllStringSubmatch(css, -1) {
			syning := stilsyning.FindStringSubmatch(r[2])
			if syning == nil {
				continue
			}
			ingen := strings.EqualFold(syning[1], "none")
			for _, v := range strings.Split(r[1], ",") {
				v = strings.TrimSpace(v)
				k := stilklasse.FindStringSubmatch(v)
				if k != nil {
					a.gøymt[k[1]] = ingen
				}
			}
		}
	}
	return a.gøymt
}

// utanMedia tek @media-bolkane ut or eit stilark.
func utanMedia(css string) string {
	var ut strings.Builder
	for {
		i := strings.Index(css, "@media")
		if i < 0 {
			break
		}
		ut.WriteString(css[:i])
		css = css[i:]
		djup, slutt := 0, len(css)
		for j, r := range css {
			if r == '{' {
				djup++
			} else if r == '}' {
				if djup--; djup <= 0 {
					slutt = j + 1
					break
				}
			}
		}
		css = css[slutt:]
	}
	ut.WriteString(css)
	return ut.String()
}

func (a *arkiv) les(namn string) ([]byte, error) {
	f, ok := a.filer[namn]
	if !ok {
		return nil, fmt.Errorf("manglar %s", namn)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// OpnaBilete gjev biletet med dette namnet, og kva slag det er.
func OpnaBilete(sti, namn string) ([]byte, string, error) {
	z, err := zip.OpenReader(sti)
	if err != nil {
		return nil, "", err
	}
	defer z.Close()
	a := nyttArkiv(&z.Reader)
	for stig, n := range a.namn {
		if n != namn {
			continue
		}
		if a.filer[stig].UncompressedSize64 > storstBilet {
			return nil, "", fmt.Errorf("%s er for stort", namn)
		}
		raatt, err := a.les(stig)
		return raatt, bileteslag[strings.ToLower(path.Ext(stig))], err
	}
	return nil, "", fmt.Errorf("manglar %s", namn)
}

// bilete gjev biletet elementet peikar paa, eller nil.
func (a *arkiv) bilete(n *html.Node, side string) *bok.Picture {
	if a == nil {
		return nil
	}
	for _, k := range strings.Fields(attr(n, "class")) {
		if a.gøymde()[k] {
			return nil
		}
	}
	src := attr(n, "src")
	if n.DataAtom != atom.Img { // <image> i ein svg
		src = attr(n, "href")
	}
	if i := strings.IndexAny(src, "#?"); i >= 0 {
		src = src[:i]
	}
	if s, err := url.PathUnescape(src); err == nil {
		src = s
	}
	sti := path.Join(path.Dir(side), src)
	p := a.paaStig(sti)
	if p == nil {
		return nil
	}
	if p.Width > 0 && p.Width < minstBilete ||
		p.Height > 0 && p.Height < minstBilete {
		return nil
	}
	ut := *p
	// «image» og filnamnet er det forlagi skriv naar dei ikkje hev
	// skildra biletet.
	alt := rein(attr(n, "alt"))
	low := strings.ToLower(alt)
	if low != "image" && low != "images" &&
		!strings.EqualFold(alt, path.Base(sti)) {
		ut.Alt = alt
	}
	return &ut
}

// paaStig er biletet paa stigen, maalt fyrste gongen nokon spyr.
func (a *arkiv) paaStig(sti string) *bok.Picture {
	namn := a.namn[sti]
	if namn == "" {
		return nil
	}
	p := a.sett[sti]
	if p == nil {
		p = &bok.Picture{Src: namn}
		p.Width, p.Height = a.maal(sti)
		a.sett[sti] = p
	}
	return p
}

// maal er breiddi og høgdi, eller 0 naar me ikkje veit deim.
func (a *arkiv) maal(sti string) (int, int) {
	f := a.filer[sti]
	r, err := f.Open()
	if err != nil {
		return 0, 0
	}
	defer r.Close()
	if strings.EqualFold(path.Ext(sti), ".svg") {
		return svgmaal(r)
	}
	c, _, err := image.DecodeConfig(r)
	if err != nil {
		return 0, 0
	}
	return c.Width, c.Height
}

// svgmaal les storleiken av det fyrste elementet i ei teikning.
func svgmaal(r io.Reader) (int, int) {
	raatt, _ := io.ReadAll(io.LimitReader(r, 16<<10))
	x := xml.NewDecoder(bytes.NewReader(raatt))
	x.Strict = false
	for {
		t, err := x.Token()
		if err != nil {
			return 0, 0
		}
		e, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		var b, h float64
		var rute []string
		for _, a := range e.Attr {
			switch a.Name.Local {
			case "width":
				b = pikslar(a.Value)
			case "height":
				h = pikslar(a.Value)
			case "viewBox":
				rute = strings.Fields(strings.ReplaceAll(
					a.Value, ",", " "))
			}
		}
		if (b == 0 || h == 0) && len(rute) == 4 {
			b, h = pikslar(rute[2]), pikslar(rute[3])
		}
		return int(math.Round(b)), int(math.Round(h))
	}
}

func pikslar(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil || n < 0 || n > 1e5 {
		return 0
	}
	return n
}

// stort segjer um biletet lyt standa for seg sjølv, og ikkje i lina.
func stort(p *bok.Picture) bool {
	return p.Height > linebilete || p.Width > 4*linebilete
}
