package tei

import (
	"os"
	"strings"
	"testing"
)

const lite = `<TEI xmlns="http://www.tei-c.org/ns/1.0">
<teiHeader><fileDesc><titleStmt><title>Prøve</title></titleStmt>
<sourceDesc><bibl type="digitalSource"><name>HISe</name>
<idno type="URL">https://www.ibsen.uio.no/x</idno>
<availability><licence target="https://cc/by-nc">
<ab>CC BY-NC 4.0</ab></licence></availability></bibl>
</sourceDesc></fileDesc>
<profileDesc><particDesc><listPerson>
<person xml:id="BUD"><persName>Budet</persName></person>
</listPerson></particDesc></profileDesc></teiHeader>
<standOff><listEvent><event type="print" when="1879"/></listEvent>
</standOff>
<text><front><div><head>PROLOG</head><lg><lg><l>Ein.</l>
<l>Tvo.</l></lg><lg><l>Tri.</l></lg></lg></div><castList>
<castItem sameAs="NORA"><role>NORA</role>, <roleDesc>hans
hustru</roleDesc></castItem></castList></front>
<body><div type="act"><head><pb n="2"/>FØRSTE AKT</head>
<stage>En stue.</stage>
<sp who="#NORA"><speaker>NORA</speaker>
<p>Gem juletræet. <stage>(til budet)</stage> Hvormeget
 –?</p></sp>
<div type="scene"><head>Scene 2</head>
<sp who="#BUD"><speaker>BUDET</speaker><p>Femti øre.</p></sp>
<sp who="#NORA"><speaker>NORA</speaker><lg><l>Ja, <emph>ja</emph>
</l><l>nej.</l></lg></sp>
</div></div></body></text></TEI>`

func TestLes(t *testing.T) {
	s, err := Les("prove", strings.NewReader(lite))
	if err != nil {
		t.Fatal(err)
	}
	if s.Tittel != "Prøve" || s.Aar != "1879" ||
		s.Lisens != "CC BY-NC 4.0" || s.Kjelde != "HISe" {
		t.Errorf("hovud: %+v", s)
	}
	if len(s.Akter) != 2 || s.Akter[0].Tittel != "PROLOG" ||
		s.Akter[1].Tittel != "FØRSTE AKT" {
		t.Fatalf("akter: %+v", s.Akter)
	}
	prolog := ""
	for _, b := range s.Akter[0].Blokker {
		if b.Slag != Vers {
			t.Errorf("prologen: %+v", b)
		}
		if b.Fyrst {
			prolog += "| "
		}
		prolog += b.Avsnitt[0].tekst() + " "
	}
	if prolog != "| Ein. Tvo. | Tri. " {
		t.Errorf("prologen: %q", prolog)
	}
	nora := s.Rolle["NORA"]
	if nora == nil || nora.Skildring != "hans hustru" {
		t.Fatalf("nora: %+v", nora)
	}
	if nora.Replikkar != 2 || nora.FyrstReplikk != 1 {
		t.Errorf("nora tel: %+v", nora)
	}
	if nora.FyrstTekst != "Gem juletræet. Hvormeget –?" {
		t.Errorf("fyrste: %q", nora.FyrstTekst)
	}
	if b := s.Rolle["BUD"]; b == nil || b.Namn != "Budet" {
		t.Errorf("bud: %+v", b)
	}
	b, _, ok := s.Finn(3)
	if !ok || b.Tekst() != "Ja, ja / nej." {
		t.Errorf("vers: %+v", b)
	}
	bitar := s.Akter[1].Blokker[1].Avsnitt[0].Bitar
	if len(bitar) != 3 || !bitar[1].Anvisning {
		t.Errorf("bitar: %+v", bitar)
	}
}

// Anvisningar og nummer i ei strofa er med, òg naar strofone stend i
// kvarandre.
func TestStrofe(t *testing.T) {
	s, err := Les("prove", strings.NewReader(`<TEI><teiHeader/><text>
<body><div><sp who="#A"><speaker>A</speaker><lg><head>1</head>
<lg><l>Ein,</l><stage>(ler)</stage><l>tvo.</l></lg><lg><l>Tri.</l>
</lg></lg></sp></div></body></text></TEI>`))
	if err != nil {
		t.Fatal(err)
	}
	b := s.Akter[0].Blokker[0]
	got := ""
	for _, a := range b.Avsnitt {
		got += a.Bitar[0].Tekst + "|"
	}
	if got != "1|Ein,|(ler)|tvo.|Tri.|" {
		t.Errorf("strofa: %q", got)
	}
	if b.Tekst() != "Ein, / tvo. / Tri." || s.Rolle["A"].Ord != 3 {
		t.Errorf("replikken: %q", b.Tekst())
	}
}

// TestKorpus les alle henta stykke, naar dei finst.
func TestKorpus(t *testing.T) {
	mappe := "../../bøker/ibsen"
	if _, err := os.Stat(mappe); err != nil {
		t.Skip("inkje korpus; go run ./cmd/dracor")
	}
	alle, err := LesMappe(mappe)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range alle {
		utan := 0
		for _, r := range s.Roller {
			if r.Replikkar == 0 {
				utan++
			}
		}
		t.Logf("%s %-36s akter %d replikkar %4d roller %2d "+
			"(tause %d) %s", s.Aar, s.Tittel, len(s.Akter),
			s.Replikkar, len(s.Roller), utan, s.Lisens)
		if s.Replikkar == 0 || len(s.Akter) == 0 {
			t.Errorf("%s: tomt", s.Id)
		}
	}
}
