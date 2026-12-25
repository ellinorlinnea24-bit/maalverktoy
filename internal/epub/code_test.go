package epub

import (
	"testing"

	"aasen/internal/bok"
)

func codeBook(t *testing.T, body string) []*bok.Blokk {
	t.Helper()
	b := oppdikta(t, `<title>Prøve</title>`,
		[2]string{"stil.css", `
p.lst { font-family: "Courier New", monospace }
span.w { font-family: monospace } p.x { font-family: serif }`},
		[2]string{"a.xhtml", `<html><head><link rel="stylesheet" ` +
			`href="stil.css"/></head><body>` + body +
			`</body></html>`})
	return b.Kapittel[0].Blokker
}

// Kvart mellomrom og kvart lineskift i <pre> stend; ein tab er fire.
func TestPre(t *testing.T) {
	bl := codeBook(t, "<p>Fyrst   ei\nlina med <code>ku = 1</code>.</p>"+
		"<pre><code>\nfor {\n\tku  = 2\n\n    hest()\n}\n</code></pre>"+
		"<p>Sidan.</p>")
	if len(bl) != 3 {
		t.Fatalf("%d blokker", len(bl))
	}
	if g := bl[0].Tekst(); g != "Fyrst ei lina med ku = 1." {
		t.Errorf("%q", g)
	}
	if x := bl[0].Bitar; len(x) != 3 || x[0].Code || !x[1].Code ||
		x[1].T != "ku = 1" {
		t.Errorf("%+v", x)
	}
	want := "for {\n    ku  = 2\n\n    hest()\n}"
	if g := bl[1].Tekst(); bl[1].Slag != bok.Code || !bl[1].Fyrst ||
		g != want {
		t.Errorf("%s %q, vil ha %q", bl[1].Slag, g, want)
	}
	if bl[2].Slag != bok.Avsnitt {
		t.Errorf("%s", bl[2].Slag)
	}
}

// Sume bøker hev kvar line som eitt avsnitt, og skrifti i stilarket.
func TestMonospaceClass(t *testing.T) {
	bl := codeBook(t, `<p class="x">Tekst med <span class="w">ku()</span>`+
		` i.</p><p class="lst">ku()</p><p class="lst">hest()</p>`+
		`<p class="x">Meir tekst.</p>`)
	if len(bl) != 4 {
		t.Fatalf("%d blokker", len(bl))
	}
	for i, want := range []struct {
		slag  string
		first bool
	}{{bok.Avsnitt, false}, {bok.Code, true}, {bok.Code, false},
		{bok.Avsnitt, false}} {
		if bl[i].Slag != want.slag || bl[i].Fyrst != want.first {
			t.Errorf("%d: %s %v", i, bl[i].Slag, bl[i].Fyrst)
		}
	}
	if x := bl[0].Bitar; len(x) != 3 || !x[1].Code {
		t.Errorf("%+v", x)
	}
}
