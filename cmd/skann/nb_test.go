package main

import (
	"archive/zip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJoinHyphenAndPageMark(t *testing.T) {
	j := &joiner{hyphened: map[string]bool{"sol-huset": true},
		plain: map[string]bool{}}
	cases := []struct {
		lines []string
		want  string
	}{
		{[]string{"Ho sette seg ved vind-", "auga og venta"},
			"Ho sette seg ved vindauga og venta"},
		{[]string{"ei gammal stall-", "lykt"},
			"ei gammal stall-lykt"},
		{[]string{"inn i Sol-", "huset no"},
			"inn i Sol-huset no"},
		{[]string{"Ho sette seg ved vind-",
			markOpen + "[s. 8]" + markClose + "auga og venta"},
			"Ho sette seg ved vindauga [s. 8] og venta"},
		{[]string{markOpen + "[s. 5]" + markClose + "- Kom no inn",
			"att til meg - sa ho"},
			"[s. 5] – Kom no inn att til meg – sa ho"},
	}
	for _, c := range cases {
		if got := j.join(c.lines); got != c.want {
			t.Errorf("join %q\n got %q\nwant %q", c.lines, got,
				c.want)
		}
	}
}

func TestStandardFixes(t *testing.T) {
	var log strings.Builder
	in := "Det regna lenge. 1 morgon var alt vått. Ho gløymde à " +
		"lukke. Side 1 av 2. Eg og Per, du og."
	want := "Det regna lenge. I morgon var alt vått. Ho gløymde å " +
		"lukke. Side 1 av 2. Eg og Per, du òg."
	got := standardFixes(in, languages["nn"], &log)
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestBokmaalKeepsOg(t *testing.T) {
	var log strings.Builder
	in := "[s. 9] Det regnet lenge. 1 morgen kommer hun, og. Han " +
		"glemte à lukke."
	want := "[s. 9] Det regnet lenge. I morgen kommer hun, og. Han " +
		"glemte å lukke."
	got := standardFixes(in, languages["nb"], &log)
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	report := checkReport(got, known{}, languages["nb"], log.String())
	if strings.Contains(report, "òg") {
		t.Errorf("the Bokmål report talks of «òg»:\n%s", report)
	}
	if !strings.Contains(report, "before a stop: 1, pages 9\n") {
		t.Errorf("«og» before a stop is not listed:\n%s", report)
	}
}

func TestLanguageReachesOCRAndMetadata(t *testing.T) {
	for _, c := range []struct{ lang, models, file, meta string }{
		{"nn", "nn-NO,nb-NO", "ocr.tsv", "(Apple Vision, nn-NO)"},
		{"nb", "nb-NO,nn-NO", "ocr-nb.tsv", "(Apple Vision, nb-NO)"},
	} {
		l := languages[c.lang]
		got := strings.Join(l.visionArgs([]string{"a.jpg"}), " ")
		if want := "--use " + c.models + " a.jpg"; got != want {
			t.Errorf("%s: args %q, want %q", c.lang, got, want)
		}
		o := nbOptions{id: "digibok_1", work: "w", lang: l}
		if want := "w/digibok_1/" + c.file; o.ocrFile() != want {
			t.Errorf("%s: %q, want %q", c.lang, o.ocrFile(), want)
		}
		head := frontMatter(nbMeta{Title: "Steinbrua"}, o.urn(), l)
		if !strings.Contains(head, c.meta) {
			t.Errorf("%s: %q not in\n%s", c.lang, c.meta, head)
		}
	}
}

// The EPUB carries the book's language and lands on the shelf asked
// for.
func TestEpubLanguageAndShelf(t *testing.T) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("no pandoc")
	}
	for _, code := range []string{"nn", "nb"} {
		o := nbOptions{slug: "steinbrua", shelf: t.TempDir(),
			lang: languages[code]}
		text := "---\ntitle: Steinbrua\n---\n\n## 1\n\n" +
			"[s. 5] Det regnet lenge.\n"
		err := os.WriteFile(o.book(), []byte(text), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeEpub(o); err != nil {
			t.Fatal(err)
		}
		opf := readZipped(t, filepath.Join(o.shelf, "steinbrua.epub"),
			".opf")
		want := "<dc:language>" + code + "</dc:language>"
		if !strings.Contains(opf, want) {
			t.Errorf("%s: no %s in\n%s", code, want, opf)
		}
	}
}

// readZipped gives the first file in the zip whose name ends in ext.
func readZipped(t *testing.T, path, ext string) string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ext) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	t.Fatalf("no %s in %s", ext, path)
	return ""
}

func TestReplaceWord(t *testing.T) {
	got, n := replaceWord("deg óg, óg óg. lóg", "óg", "òg")
	if got != "deg òg, òg òg. lóg" || n != 3 {
		t.Errorf("got %q, %d", got, n)
	}
}

func TestAutofix(t *testing.T) {
	k := known{"lampa": true, "òg": true, "idé": true, "ide": false,
		"skulen": true, "nei": true}
	delete(k, "ide")
	var log strings.Builder
	in := "Iampa lyste, han óg. Ein ide om Skuien. Neil"
	want := "lampa lyste, han óg. Ein idé om Skulen. Nei!"
	if got := autofix(in, k, &log); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestUnknownWordsHavePages(t *testing.T) {
	k := known{"han": true, "gjekk": true}
	text := "[s. 5] Han gjekk morkande [s. 6] morkande han"
	u := unknownWords(text, k)
	s := u["morkande"]
	if s == nil || s.n != 2 || strings.Join(s.pages, ",") != "5,6" {
		t.Errorf("got %+v", s)
	}
}

func TestRepairLabels(t *testing.T) {
	in := []string{"", "", "148", "149", "10", "11", "", "", "152",
		"153", ""}
	want := []string{"", "", "148", "149", "150", "151", "", "",
		"152", "153", ""}
	in2 := []string{"7", "8", "", "", "11"}
	want2 := []string{"7", "8", "9", "10", "11"}
	for c, l := range [][2][]string{{in, want}, {in2, want2}} {
		var ps []nbPage
		for _, s := range l[0] {
			ps = append(ps, nbPage{label: s})
		}
		repairLabels(ps)
		for i, p := range ps {
			if p.label != l[1][i] {
				t.Errorf("case %d page %d: %q, want %q", c, i,
					p.label, l[1][i])
			}
		}
	}
}

func TestCatalogue(t *testing.T) {
	md := catalogue(map[string]string{
		"Tittel":    "Steinbrua : roman",
		"Forfatter": "Nordmo, Kari (1901-1980)",
		"Publisert": "Oslo:Fjordforlaget, 1955",
	}, "")
	if md.Title != "Steinbrua" || md.Subtitle != "roman" ||
		md.Author != "Kari Nordmo" || md.Year != "1955" {
		t.Errorf("got %+v", md)
	}
}
