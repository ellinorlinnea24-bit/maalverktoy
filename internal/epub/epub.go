// Package epub les EPUB-bøker (2 og 3) til kapittel med rein, flat
// sats: kvar blokk (avsnitt, overskrift, line i eit dikt) vert eit
// barn av arket, so rifta i lesaren kann skjera under ei line.
//
// Berre tekst og enkel utheving vert med. Bilete, lenkjor, stilark og
// klassar fell burt; dei høyrer til forlaget si sats, ikkje til boki.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Bok er ei EPUB-bok, eller ei bok i Markdown (md.go).
type Bok struct {
	Id          string // filnamnet utan .epub
	Tittel      string
	Undertittel string // «roman»
	Forfattar   string
	Aar         string // aaret verket vart skrive, um me veit det
	Utgjeven    string // aaret denne utgaava kom, etter fili sjølv
	Utgjeving   string // «Oslo: Gyldendal, 1957»
	Kjelde      string // adressa skanningi er henta fraa
	Maal        string // dc:language, t.d. «nn», «nb», «no»
	Sider       int    // siste prenta sida, um sidone er merkte
	Kapittel    []Kapittel
}

// Kapittel er eitt dokument i lesestigen (spine).
type Kapittel struct {
	Tittel  string
	Bolk    string       // bolken i boki: «I. Siss og Unn»
	Side    int          // prenta sida kapitlet byrjar paa, eller 0
	Blokker []*bok.Blokk // teksten; Sats teiknar honom
	Tekst   string       // rein tekst, til kort og ordtilfang
	// Bitar er kapitlet i strofepar naar det er tvimaalt, elles nil.
	Bitar []Bit
	Maal  [2]string // maalet paa kvar sida av pari
}

// LesMappe les alle .md- og .epub-filene i mappa, sortert etter
// forfattar og tittel. Finst same boki i baae formene, gjeld .md: ho
// hev sidetali. Ei fil som ikkje lèt seg lesa, vert hoppa yver med ein
// feil.
func LesMappe(mappe string) ([]*Bok, []error) {
	md, err := filepath.Glob(filepath.Join(mappe, "*.md"))
	if err != nil {
		return nil, []error{err}
	}
	filer, _ := filepath.Glob(filepath.Join(mappe, "*.epub"))
	var bøker []*Bok
	var feil []error
	sett := map[string]bool{}
	for _, f := range append(md, filer...) {
		stomn := strings.TrimSuffix(f, filepath.Ext(f))
		if sett[stomn] {
			continue
		}
		les := Les
		if strings.HasSuffix(f, ".md") {
			les = LesMd
		}
		b, err := les(f)
		if err != nil {
			namn := filepath.Base(f)
			feil = append(feil, fmt.Errorf("%s: %w", namn, err))
			continue
		}
		sett[stomn] = true
		bøker = append(bøker, b)
	}
	aar, err := lesAar(filepath.Join(mappe, Aartavla))
	if err != nil {
		feil = append(feil, err)
	}
	for _, b := range bøker {
		if a, ok := aar[b.Id]; ok {
			b.Aar = a
		}
	}
	sort.SliceStable(bøker, func(i, j int) bool {
		a, b := bøker[i], bøker[j]
		if a.Forfattar != b.Forfattar {
			return a.Forfattar < b.Forfattar
		}
		return a.Tittel < b.Tittel
	})
	return bøker, feil
}

// Aartavla er fila attmed bøkene der aari er skrivne for hand: kvar
// line er filnamnet utan ending og aaret verket vart skrive. Ei EPUB
// fører berre naar utgaava kom, og det er eit anna aar.
const Aartavla = "aar.txt"

var reAar = regexp.MustCompile(`^\d{3,4}$`)

// lesAar les tavla. Det som stend etter «#», er merknader.
func lesAar(sti string) (map[string]string, error) {
	raatt, err := os.ReadFile(sti)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ut := map[string]string{}
	for i, l := range strings.Split(string(raatt), "\n") {
		l, _, _ = strings.Cut(l, "#")
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if len(f) != 2 || !reAar.MatchString(f[1]) {
			return ut, fmt.Errorf("%s, line %d: vil ha «namn aar»",
				Aartavla, i+1)
		}
		ut[f[0]] = f[1]
	}
	return ut, nil
}

// lesar les ei fil i arkivet.
type lesar func(namn string) ([]byte, error)

// Les les éi EPUB-fil.
func Les(sti string) (*Bok, error) {
	z, err := zip.OpenReader(sti)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	filer := map[string]*zip.File{}
	for _, f := range z.File {
		filer[f.Name] = f
	}
	les := func(namn string) ([]byte, error) {
		f, ok := filer[namn]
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

	opfSti, err := rotfil(les)
	if err != nil {
		return nil, err
	}
	raatt, err := les(opfSti)
	if err != nil {
		return nil, err
	}
	var p pakke
	if err := xml.Unmarshal(raatt, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", opfSti, err)
	}
	mappe := path.Dir(opfSti)

	b := &Bok{
		Id:        strings.TrimSuffix(filepath.Base(sti), ".epub"),
		Tittel:    rein(fyrst(p.Meta.Tittel)),
		Forfattar: rein(fyrst(p.Meta.Forfattar)),
		Maal:      strings.ToLower(rein(fyrst(p.Meta.Maal))),
		Utgjeven:  p.aar(),
	}
	if b.Tittel == "" {
		b.Tittel = b.Id
	}

	post := map[string]element{}
	for _, e := range p.Manifest {
		post[e.Id] = e
	}
	titlar := navTitlar(p, mappe, les)
	if len(titlar) == 0 {
		titlar = ncxTitlar(p, post, mappe, les)
	}

	for _, ref := range p.Spine.Ref {
		if ref.Linear == "no" {
			continue
		}
		e, ok := post[ref.IdRef]
		if !ok || !strings.Contains(e.Type, "html") {
			continue
		}
		namn := fullSti(mappe, e.Href)
		raatt, err := les(namn)
		if err != nil {
			continue
		}
		k := kapittel(raatt)
		if k.Tekst == "" {
			continue // umslag og bilete-sider
		}
		if t := titlar[namn]; t != "" {
			k.Tittel = t
		}
		if k.Tittel == "" {
			k.Tittel = stutt(rein(k.Tekst), 40)
		}
		b.Kapittel = append(b.Kapittel, k)
	}
	if len(b.Kapittel) == 0 {
		return nil, fmt.Errorf("ingen tekst i lesestigen")
	}
	return b, nil
}

// fullSti gjer ein href relativ til mappa om til ein sti i arkivet.
func fullSti(mappe, href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href = href[:i]
	}
	href = strings.ReplaceAll(href, "%20", " ")
	return path.Clean(path.Join(mappe, href))
}

func fyrst(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func rein(s string) string { return strings.Join(strings.Fields(s), " ") }

func stutt(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	t := string(r[:n])
	if i := strings.LastIndex(t, " "); i > n/2 {
		t = t[:i]
	}
	return t + " …"
}

// ---- Pakka (OPF) ----------------------------------------------------

type pakke struct {
	Meta struct {
		Tittel    []string `xml:"title"`
		Forfattar []string `xml:"creator"`
		Maal      []string `xml:"language"`
		Dato      []struct {
			Hending string `xml:"event,attr"`
			Dato    string `xml:",chardata"`
		} `xml:"date"`
	} `xml:"metadata"`
	Manifest []element `xml:"manifest>item"`
	Spine    struct {
		Toc string `xml:"toc,attr"`
		Ref []struct {
			IdRef  string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

// aar er aaret utgaava kom: datoen merkt «publication», elles den fyrste.
// EPUB 2 fører gjerne òg naar fili sist vart endra; det er eit anna aar.
func (p pakke) aar() string {
	ut := ""
	for _, d := range p.Meta.Dato {
		t := strings.TrimSpace(d.Dato)
		if len(t) < 4 || d.Hending == "modification" {
			continue
		}
		if ut == "" || d.Hending == "publication" {
			ut = t[:4]
		}
	}
	return ut
}

type element struct {
	Id    string `xml:"id,attr"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"media-type,attr"`
	Eigen string `xml:"properties,attr"`
}

func rotfil(les lesar) (string, error) {
	raatt, err := les("META-INF/container.xml")
	if err != nil {
		return "", err
	}
	var c struct {
		Rot []struct {
			Sti string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(raatt, &c); err != nil || len(c.Rot) == 0 {
		return "", fmt.Errorf("container.xml: ingen rootfile")
	}
	return c.Rot[0].Sti, nil
}

// titlar gjev tittelen for kvar fil; den fyrste som peikar dit, gjeld.
type titlar map[string]string

func (t titlar) set(sti, tittel string) {
	tittel = rein(tittel)
	if tittel == "" {
		return
	}
	if _, ok := t[sti]; !ok {
		t[sti] = tittel
	}
}

// navTitlar les innhaldslista i nav-dokumentet (EPUB 3).
func navTitlar(p pakke, mappe string, les lesar) titlar {
	ut := titlar{}
	for _, e := range p.Manifest {
		if !strings.Contains(" "+e.Eigen+" ", " nav ") {
			continue
		}
		sti := fullSti(mappe, e.Href)
		raatt, err := les(sti)
		if err != nil {
			return ut
		}
		rot, err := html.Parse(strings.NewReader(string(raatt)))
		if err != nil {
			return ut
		}
		navLenkjor(rot, false, path.Dir(sti), ut)
	}
	return ut
}

func navLenkjor(n *html.Node, iToc bool, mappe string, ut titlar) {
	if n.Type == html.ElementNode && n.DataAtom == atom.Nav {
		t := attr(n, "type")
		iToc = t == "" || strings.Contains(t, "toc")
	}
	erLenkje := n.Type == html.ElementNode && n.DataAtom == atom.A
	if iToc && erLenkje && attr(n, "href") != "" {
		ut.set(fullSti(mappe, attr(n, "href")), tekstAv(n))
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		navLenkjor(c, iToc, mappe, ut)
	}
}

type navPunkt struct {
	Merke   string `xml:"navLabel>text"`
	Innhald struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Under []navPunkt `xml:"navPoint"`
}

// ncxTitlar les toc.ncx (EPUB 2).
func ncxTitlar(p pakke, post map[string]element, mappe string,
	les lesar) titlar {
	ut := titlar{}
	e, ok := post[p.Spine.Toc]
	if !ok {
		return ut
	}
	sti := fullSti(mappe, e.Href)
	raatt, err := les(sti)
	if err != nil {
		return ut
	}
	var ncx struct {
		Punkt []navPunkt `xml:"navMap>navPoint"`
	}
	if xml.Unmarshal(raatt, &ncx) != nil {
		return ut
	}
	var gaa func([]navPunkt)
	gaa = func(pp []navPunkt) {
		for _, np := range pp {
			ut.set(fullSti(path.Dir(sti), np.Innhald.Src), np.Merke)
			gaa(np.Under)
		}
	}
	gaa(ncx.Punkt)
	return ut
}

// attr gjev verdien av attributten namn, same kva namnerom han har
// (epub:type kjem som Key «type» med Namespace «epub»).
func attr(n *html.Node, namn string) string {
	for _, a := range n.Attr {
		if a.Key == namn {
			return a.Val
		}
	}
	return ""
}

func tekstAv(n *html.Node) string {
	var b strings.Builder
	var gaa func(*html.Node)
	gaa = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			gaa(c)
		}
	}
	gaa(n)
	return rein(b.String())
}
