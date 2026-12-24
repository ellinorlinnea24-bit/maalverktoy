package tei

import (
	"encoding/xml"
	"io"
	"strings"
	"unicode"
)

// node er eit XML-element med borni sine, i rekkjefylgd.
type node struct {
	namn  string
	attr  map[string]string
	born  []*node
	tekst string // berre for tekstnodar (namn == "")
}

func (n *node) fyrst(namn string) *node {
	if n == nil {
		return nil
	}
	for _, b := range n.born {
		if b.namn == namn {
			return b
		}
	}
	return nil
}

// finn gjeng djupt og gjev den fyrste noden med namnet.
func (n *node) finn(namn string) *node {
	if n == nil {
		return nil
	}
	for _, b := range n.born {
		if b.namn == namn {
			return b
		}
		if f := b.finn(namn); f != nil {
			return f
		}
	}
	return nil
}

// alle gjev alle nodar med namnet, djupt.
func (n *node) alle(namn string, ut []*node) []*node {
	if n == nil {
		return ut
	}
	for _, b := range n.born {
		if b.namn == namn {
			ut = append(ut, b)
		}
		ut = b.alle(namn, ut)
	}
	return ut
}

// tekstav samlar all tekst under noden, med eitt mellomrom millom
// ord. Sidetal (<pb>) har ingen tekst og fell burt av seg sjølv.
func (n *node) tekstav() string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var gaa func(*node)
	gaa = func(n *node) {
		if n.namn == "" {
			b.WriteString(n.tekst)
		}
		for _, c := range n.born {
			gaa(c)
		}
	}
	gaa(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func lesTre(r io.Reader) (*node, error) {
	d := xml.NewDecoder(r)
	rot := &node{}
	stabel := []*node{rot}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return rot, nil
		}
		if err != nil {
			return nil, err
		}
		topp := stabel[len(stabel)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{namn: t.Name.Local,
				attr: map[string]string{}}
			for _, a := range t.Attr {
				n.attr[a.Name.Local] = a.Value
			}
			topp.born = append(topp.born, n)
			stabel = append(stabel, n)
		case xml.EndElement:
			stabel = stabel[:len(stabel)-1]
		case xml.CharData:
			n := &node{tekst: string(t)}
			topp.born = append(topp.born, n)
		}
	}
}

// avsnitt les eit <p> eller <l>: tekst, <stage> inne i lina, <emph>.
func avsnitt(p *node, vers bool) Avsnitt {
	a := Avsnitt{Vers: vers}
	a.samla(p, false, false)
	// Mellomrom fyrst og sist i avsnittet fell burt.
	if len(a.Bitar) > 0 {
		a.Bitar[0].Tekst = strings.TrimLeft(a.Bitar[0].Tekst, " ")
		k := len(a.Bitar) - 1
		a.Bitar[k].Tekst = strings.TrimRight(a.Bitar[k].Tekst, " ")
	}
	return a
}

func (a *Avsnitt) samla(n *node, anv, uth bool) {
	for _, c := range n.born {
		switch c.namn {
		case "":
			a.leggTil(mellomrom(c.tekst), anv, uth)
		case "pb", "lb", "note":
			// sidetal og notar fylgjer ikkje med i lesinga
		case "stage":
			a.samla(c, true, uth)
		case "emph", "hi":
			a.samla(c, anv, true)
		default:
			a.samla(c, anv, uth)
		}
	}
}

// leggTil legg tekst til den siste biten naar merkinga er den same.
func (a *Avsnitt) leggTil(t string, anv, uth bool) {
	if t == "" {
		return
	}
	k := len(a.Bitar) - 1
	if k >= 0 && a.Bitar[k].Anvisning == anv &&
		a.Bitar[k].Uthevd == uth {
		a.Bitar[k].Tekst += t
		return
	}
	a.Bitar = append(a.Bitar, Bit{Tekst: t, Anvisning: anv, Uthevd: uth})
}

// mellomrom slær saman alle rader av kvitt til eitt mellomrom, men
// held paa eitt mellomrom i endane, so bitar ikkje vert limte saman.
func mellomrom(s string) string {
	var b strings.Builder
	kvitt := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			kvitt = true
			continue
		}
		if kvitt {
			b.WriteByte(' ')
			kvitt = false
		}
		b.WriteRune(r)
	}
	if kvitt {
		b.WriteByte(' ')
	}
	return b.String()
}
