package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Ordi er uppdikta. «snig» er noko anna paa norsk enn paa dansk: der
// heiter det danske ordet «snik», og Aasen segjer det.
const danishForms = `snig	snig		sb.	1
snigen	snig		sb.	1
snigens	snig		sb.	1
gvanke	gvanke		sb.	2
gvankens	gvanke		sb.	2
gvank	gvank		sb.	3
gvankens	gvank		sb.	3
flomme	flomme		vb.	4
flommede	flomme		vb.	4
gvåse	gvåse		vb.	5
snurhed	snurhed		sb.	6
hus	hus		sb.	7
huset	hus		sb.	7
SNIG	SNIG		fork.	8
gjælte	gjælte		sb.	9
kælt	kælt		adj.	10
`

const danishAasen = `{"id":"1","ord":"Snik","slag":"namnord",` +
	`"tyding":"1) Snig, Falskhed. 2) en Sygdom."}
{"id":"2","ord":"Snig","slag":"namnord","tyding":"tynde Kviste."}
{"id":"3","ord":"Kvil","slag":"namnord","tyding":"Gvanke; en Gvanke."}
{"id":"4","ord":"Mus","slag":"namnord","tyding":"et Huus, Huus, Huus, ` +
	`Huus, Huus, Huus, Huus, Huus, Huus, Huus."}
{"id":"5","ord":"Sjaa","slag":"namnord","tyding":"– snig, s. gvo."}
`

func danishFixture(t *testing.T) {
	eigenBuffer(t)
	t.Setenv("SLAAUPP_ORDBANK", "")
	mappa, err := bufferMappa()
	if err != nil {
		t.Fatal(err)
	}
	aasen := filepath.Join(mappa, "aasen.ndjson")
	t.Setenv("SLAAUPP_AASEN", aasen)
	for fil, tekst := range map[string]string{
		filepath.Join(mappa, ddoBuffer): danishForms,
		filepath.Join(mappa, odsBuffer): "Gvolm\t\tsb.\t1\n",
		aasen:                           danishAasen,
	} {
		if err := os.WriteFile(fil, []byte(tekst), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDanishLemmas(t *testing.T) {
	danishFixture(t)
	for _, d := range []struct {
		word, lemma, class, norwegian string
	}{
		{"Snig", "snig", "namnord", "snik"}, // Aasen veit det
		{"Snigens", "snig", "namnord", "snik"},
		{"Gvankens", "gvanke", "namnord", "gvanke"}, // det vanlegaste
		{"flommed", "flomme", "gjerningord", "flomme"},
		{"gvaase", "gvåse", "gjerningord", "gvåse"},
		{"Snurhed", "snurhed", "namnord", "snurhet"},
		{"Huus", "hus", "namnord", "hus"},
		{"Kjælt", "kælt", "kjenneord", "kjælt"},
		{"gvolm", "gvolm", "namnord", "gvolm"}, // berre i ODS
	} {
		ll, err := danishLemmas(context.Background(), d.word)
		if err != nil || len(ll) == 0 {
			t.Errorf("%s: %+v, %v", d.word, ll, err)
			continue
		}
		l := ll[0]
		if l.Lemma != d.lemma || l.Class != d.class ||
			l.Tail || l.Norwegian[0] != d.norwegian {
			t.Errorf("%s: fekk %+v", d.word, l)
		}
	}
	if ll, _ := danishLemmas(context.Background(), "Gvem"); ll != nil {
		t.Errorf("eit ukjent ord gav %+v", ll)
	}
}

// Det heile ordet stend fyrst, og sisteleden etter.
func TestDanishTail(t *testing.T) {
	danishFixture(t)
	ll, err := danishLemmas(context.Background(), "Gvankehuset")
	if err != nil || len(ll) != 2 {
		t.Fatalf("fekk %+v, %v", ll, err)
	}
	if ll[0].Lemma != "gvankehus" || ll[0].Tail ||
		ll[1].Lemma != "hus" || !ll[1].Tail {
		t.Errorf("fekk %+v", ll)
	}
	ll, _ = danishLemmas(context.Background(), "ihuset")
	if len(ll) != 1 || ll[0].Lemma != "hus" || !ll[0].Tail {
		t.Errorf("ihuset: %+v", ll)
	}
}

func TestNorwegian(t *testing.T) {
	t.Setenv("SLAAUPP_ORDBANK", "/finst/ikkje")
	eigenBuffer(t)
	for _, d := range []struct {
		danish, printed, first string
		class                  ordklassa
	}{
		{"gvog", "gvog", "gvok", klasseNamnord},
		{"gvinde", "gvinde", "gvinne", klasseNamnord},
		{"snig", "snig", "snig", klasseKjenneord}, // -ig, som «evig»
		{"gvagt", "gvagt", "gvakt", klasseNamnord},
		{"snuris", "snuriss", "snuriss", klasseKjenneord},
		{"være", "vare", "være", klasseGjerningord},
	} {
		ut := norwegian(context.Background(), d.danish, d.printed,
			d.class, &aasenKey{})
		if ut[0] != d.first || !slices.Contains(ut, d.danish) {
			t.Errorf("%s: %v, vil ha %s fyrst", d.danish, ut,
				d.first)
		}
	}
}

func TestSenseHeads(t *testing.T) {
	ut := senseHeads("at gvide, kjende; have mærket. Ogsaa andet.")
	if !slices.Equal(ut, []string{"gvide", "kende"}) {
		t.Errorf("fekk %q", ut)
	}
}
