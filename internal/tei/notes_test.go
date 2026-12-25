package tei

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const noted = `<TEI><teiHeader/><text><body>
<div><head>AKT</head><stage>Ei stova.</stage>
<sp who="#A"><speaker>KARI</speaker><p>Kua er <emph>borte</emph>
att.</p></sp></div>
<div><head>NY AKT</head>
<sp who="#A"><speaker>KARI</speaker><lg><l>Ho kom.</l></lg></sp>
</div></body></text></TEI>`

// after er noti som skal standa etter text; from er kvar ein leitar.
func after(t *testing.T, s *Stykke, text string, from int) *Note {
	t.Helper()
	all := s.Letters()
	i := strings.Index(string(all[from:]), text)
	if i < 0 {
		t.Fatalf("%q stend ikkje der", text)
	}
	at := from + len([]rune(string(all[from:])[:i])) + len([]rune(text))
	return &Note{At: at, Last: Last(all[:at]),
		Runs: []Run{{Text: text}}}
}

// marked er teksti i akti med merki i klammer.
func marked(a Akt) string {
	var s strings.Builder
	for _, b := range a.Blokker {
		for _, p := range b.Avsnitt {
			for _, x := range p.Bitar {
				if x.Note != nil {
					s.WriteString("[" + x.Note.Mark + "]")
				}
				s.WriteString(x.Tekst)
			}
			s.WriteString("|")
		}
	}
	return s.String()
}

func TestSetNotes(t *testing.T) {
	s, err := Les("prove", strings.NewReader(noted))
	if err != nil {
		t.Fatal(err)
	}
	words := s.Akter[0].Blokker[1].Tekst()
	wrong := after(t, s, "er", 0)
	wrong.Last = "noko"
	notes := []*Note{
		after(t, s, "stova", 0), after(t, s, "KARI", 0),
		after(t, s, "Kua", 0), wrong, after(t, s, "borte", 0),
		after(t, s, "kom", 0),
	}
	if n := s.SetNotes(notes); n != 5 {
		t.Errorf("%d notar, venta 5", n)
	}
	if g := marked(s.Akter[0]); g !=
		"Ei stova[1].|[2]Kua[3] er borte[4] att.|" {
		t.Errorf("fyrste akti: %q", g)
	}
	if g := marked(s.Akter[1]); g != "Ho kom[1].|" {
		t.Errorf("andre akti: %q", g)
	}
	if g := s.Akter[0].Blokker[1].Tekst(); g != words {
		t.Errorf("replikken vart %q", g)
	}
}

func TestReadNotes(t *testing.T) {
	play := filepath.Join(t.TempDir(), "prove.xml")
	if err := os.WriteFile(play, []byte(noted), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LesFil(play)
	if err != nil || len(s.Akter[0].Notes) != 0 {
		t.Fatalf("utan notar: %v", err)
	}
	file := NotesFile(play)
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`[{"at":10,"last":"Eistova","runs":[{"t":"rom"}]},` +
		`{"at":10,"last":"TEistova","runs":[{"t":"rom","em":true}]}]`)
	s, err = LesFil(play)
	if err != nil {
		t.Fatal(err)
	}
	n := s.Akter[0].Notes
	if len(n) != 1 || !n[0].Runs[0].Italic || n[0].Mark != "1" {
		t.Errorf("notone: %+v", n)
	}
	write("{")
	if _, err := LesFil(play); err == nil {
		t.Error("ei øydelagd fil gav ingen feil")
	}
}
