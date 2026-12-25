package epub

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// tome er elementi som aldri hev noko i seg, og som HTML difor veit er
// ferdige.
var tome = map[string]bool{"area": true, "base": true, "br": true,
	"col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true}

var bom = []byte("\uFEFF")

// lesXhtml les ei side. Ei EPUB er XHTML, og der er <title/> eit heilt
// element. HTML-tolken ser berre byrjingi paa det, og tek heile resten
// av sida for ein tittel. Difor fær kvart slikt element enden sin
// skriven ut fyrst.
//
// Merket U+FEFF, som sume program set fremst i fili, er ikkje tekst. Vert
// det staande, let tolken att <head>, og tittelen kjem ut paa sida.
func lesXhtml(raatt []byte) (*html.Node, error) {
	raatt = bytes.TrimPrefix(raatt, bom)
	z := html.NewTokenizer(bytes.NewReader(raatt))
	var ut bytes.Buffer
	for {
		slag := z.Next()
		if slag == html.ErrorToken {
			break
		}
		// Raw gjeld berre til neste kallet.
		merke := string(z.Raw())
		if slag == html.SelfClosingTagToken {
			namn, _ := z.TagName()
			if n := string(namn); !tome[n] {
				z.NextIsNotRawText()
				merke = strings.TrimSuffix(merke, "/>") +
					"></" + n + ">"
			}
		}
		ut.WriteString(merke)
	}
	return html.Parse(&ut)
}
