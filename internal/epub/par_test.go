package epub

import (
	"fmt"
	"strings"
	"testing"
)

// Strofene her er oppdikta, paa baae maali.
func diktstrofe(nr int, maal string) string {
	liner := []string{"ok ek sá þat", "þá þeir né þik"}
	if maal == "nn" {
		liner = []string{"eg ser ikkje noko", "dei veit kva ho vil"}
	}
	s := fmt.Sprintf(`<p class="nr">%d</p>`, nr)
	for _, l := range liner {
		s += fmt.Sprintf(`<p class="l">%s %d</p>`, l, nr)
	}
	return s
}

func dikt(maalB string, sisteB int) string {
	s := `<html><body><p class="chaptitle">PRØVEDIKT</p>`
	for _, lop := range [][]int{{1, 2}, {3, 4, 5}, {6}} {
		for _, n := range lop {
			s += diktstrofe(n, "non")
		}
		for _, n := range lop {
			if n == 5 {
				n = sisteB
			}
			s += diktstrofe(n, maalB)
		}
	}
	return s + `</body></html>`
}

func TestPar(t *testing.T) {
	// 9 er eit prentefeil for 5; paret skal halda likevel.
	k := kapittel([]byte(dikt("nn", 9)))
	if k.Maal != [2]string{"non", "nn"} {
		t.Fatalf("maal: %q", k.Maal)
	}
	var nr []string
	for _, b := range k.Bitar {
		if b.Par == nil {
			continue
		}
		nr = append(nr, b.Par.Nr)
		a, c := b.Par.Side[0], b.Par.Side[1]
		if len(a.liner) != 2 || len(c.liner) != 2 ||
			!strings.HasPrefix(a.liner[0].Tekst(), "ok ek") ||
			!strings.HasPrefix(c.liner[0].Tekst(), "eg ser") {
			t.Errorf("strofe %s er skeivt para: %v | %v", b.Par.Nr,
				a.Liner(), c.Liner())
		}
	}
	if s := strings.Join(nr, " "); s != "1 2 3 4 5 6" {
		t.Errorf("rekkja: %s", s)
	}
	if !strings.Contains(string(k.Bitar[0].Sats()), "<h2") {
		t.Errorf("tittelen: %q", k.Bitar[0].Sats())
	}
}

// Tvo dikt paa same maalet er ikkje ei umsetjing.
func TestIkkjePar(t *testing.T) {
	if k := kapittel([]byte(dikt("non", 5))); k.Bitar != nil {
		t.Errorf("skulle ikkje vera par: %d bitar", len(k.Bitar))
	}
	b, err := Les(lagTestbok(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range b.Kapittel {
		if k.Bitar != nil {
			t.Errorf("%s skulle ikkje vera par", k.Tittel)
		}
	}
}

func TestGjetMaal(t *testing.T) {
	for tekst, skal := range map[string]string{
		"Eg veit ikkje kva dei vil.": "nn",
		"Jeg vet ikke hva de vil.":   "nb",
		"Ok ek sá þat.":              "non",
		"ὁ λόγος καὶ ἡ φωνή":         "grc",
		"123":                        "",
	} {
		if f := GjetMaal(tekst); f != skal {
			t.Errorf("%q: %q, venta %q", tekst, f, skal)
		}
	}
}
