package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Setningane er uppdikta. Dei fyrste lærer prøvaren kva som plar standa i
// hop; dei siste hev feil i seg.
func demo(lines ...string) (*checker, *book) {
	list := words{}
	for _, w := range strings.Fields(`jeg suppen ble langt bedre med salt
		hedre
		katten sov i gaten hele natten det er lurt og nota notater
		om et kom komme fint hjem elleve års elleveårs salami pølser
		salamipølser over den store broen lommen veien huset taket
		skogen av en stein på bordet han den iden`) {
		list[w] = true
	}
	good := &book{Id: "good", Lang: "nb"}
	for n := range 60 {
		good.add(fmt.Sprintf("g%d", n), "nb",
			"Suppen ble langt bedre med salt. "+
				"Katten sov i gaten hele natten. "+
				"Han sov i den.")
	}
	bad := &book{Id: "bad", Lang: "nb"}
	for n, l := range lines {
		bad.add(fmt.Sprintf("a1.b%d", n+1), "nb", l)
	}
	return newChecker(map[string]words{"nb": list},
		[]*book{good, bad}), bad
}

func one(t *testing.T, line string) string {
	t.Helper()
	c, b := demo(line)
	var ut []string
	for _, f := range c.check(b) {
		sure := "maybe"
		if f.Sure {
			sure = "sure"
		}
		ut = append(ut, fmt.Sprintf("%s %s %s>%s %s#%d", sure, f.Kind,
			f.Word, f.Fix, f.Block, f.Nth))
	}
	return strings.Join(ut, ", ")
}

func TestCheck(t *testing.T) {
	for _, p := range []struct{ line, want string }{
		{"Katten sov igaten hele natten.",
			"sure space igaten>i gaten a1.b1#1"},
		{"Suppen ble langt hedre med salt.",
			"sure context hedre>bedre a1.b1#1"},
		{"Jeg vil hedre den store broen.", ""},
		{"Det er lurt med nota-ter.",
			"sure hyphen nota-ter>notater a1.b1#1"},
		{"Han kjøpte salami-pølser.",
			"maybe hyphen salami-pølser>salamipølser a1.b1#1"},
		{"En elleve-års katt.",
			"maybe hyphen elleve-års>elleveårs a1.b1#1"},
		{"Den lå i lornmen, og lornmen var fin.",
			"maybe swap lornmen>lommen a1.b1#1, " +
				"maybe swap lornmen>lommen a1.b1#2"},
		{"Katten sov i gaten helc natten.",
			"sure swap helc>hele a1.b1#1"},
		{"Der sto Hatten og så på Hatten.", ""}, // eit namn
		{"Suppen ble langt bedre med salt.", ""},
		// «iden» finst, men her er det den same feilen att og att.
		{"Katten sov iden store. Katten sov iden store.",
			"maybe space iden>i den a1.b1#1, " +
				"maybe space iden>i den a1.b1#2"},
	} {
		if got := one(t, p.line); got != p.want {
			t.Errorf("%q\n got %s\nwant %s", p.line, got, p.want)
		}
	}
}

// Naar «i» jamt hev runne i hop med det neste, er dei usikre med.
func TestTrust(t *testing.T) {
	line := strings.Repeat("Katten sov igaten. ", 20) + "Den sov iskogen."
	c, b := demo(line)
	ff := c.check(b)
	if l := ff[len(ff)-1]; l.Word != "iskogen" || !l.Sure {
		t.Errorf("got %+v", l)
	}
}

// Eit maal utan ordlista vert ikkje prøvt.
func TestNoList(t *testing.T) {
	c, _ := demo()
	b := &book{Id: "x", Lang: "sv"}
	b.add("a1.b1", "sv", "Katten sov igaten hele natten.")
	if ff := c.check(b); len(ff) > 0 {
		t.Errorf("got %+v", ff)
	}
}

func TestReadList(t *testing.T) {
	sti := filepath.Join(t.TempDir(), "x.tar.gz")
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	w := tar.NewWriter(z)
	for _, p := range [][2]string{{"lemma.txt", "1\t2\tikkje\tx\n"},
		{"fullformsliste.txt",
			"1\t2\tbr\xf8d\tx\n1\t2\tHus\tx\n"}} {
		w.WriteHeader(&tar.Header{Name: p[0], Mode: 0o644,
			Size: int64(len(p[1]))})
		w.Write([]byte(p[1]))
	}
	w.Close()
	z.Close()
	f.Close()
	l, err := readList(sti)
	if err != nil || len(l) != 2 || !l["brød"] || !l["hus"] {
		t.Errorf("got %v %v", l, err)
	}
}
