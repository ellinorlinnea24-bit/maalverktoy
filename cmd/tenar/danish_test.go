package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"aasen/internal/bok"
)

// danishBooks er ei ordbok der «snig» er ein kvist paa norsk og fals paa
// dansk, og der det danske ordet heiter «snik» paa norsk. Alt er uppdikta.
func danishBooks(t *testing.T, danish bool) *Bibliotek {
	entry := func(lemma, class, gloss, origin string) string {
		return fmt.Sprintf(`{"lemma":%q,"klassa":%q,"tydingar":[%q],`+
			`"upphav":[%q]}`, lemma, class, gloss, origin)
	}
	words := map[string]string{
		"naob|snik": entry("snik", "namnord", "ein annan", "") + "," +
			entry("snik", "namnord", "fals", "norrønt sník"),
		"naob|snig":  entry("snig", "namnord", "kvist", "norrønt sníg"),
		"dansk|snig": entry("snig", "namnord", "falskhed", ""),
		"naob|snige": entry("snige", "gjerningord", "aa bøya", ""),
		"ordbokapi|gvelv": entry("gvelv", "namnord", "tak", "") + "," +
			entry("gvelve", "gjerningord", "aa gvelva", ""),
	}
	lemmas := map[string]string{
		"snig": `{"lemma":"snig","class":"namnord",` +
			`"norwegian":["snik","snig"]}`,
		"gvankesnigen": `{"lemma":"gvankesnig","class":"namnord",` +
			`"norwegian":["gvankesnik"]},{"lemma":"snig",` +
			`"class":"namnord","norwegian":["snik"],"tail":true}`,
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/danish":
			if !danish {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"lemmas":[%s]}`, lemmas[q.Get("word")])
		case "/tyding":
			var k []string
			for _, n := range strings.Split(q.Get("kjelder"), ",") {
				if e := words[n+"|"+q.Get("ord")]; e != "" {
					k = append(k, fmt.Sprintf(
						`{"kjelde":%q,"uppslag":[%s]}`,
						n, e))
				}
			}
			fmt.Fprintf(w, `{"kjelder":[%s]}`, strings.Join(k, ","))
		case "/kjede":
			if q.Get("ord") == "snig" {
				io.WriteString(w, `{"kjeder":[{"maal":`+
					`"dansk","steg":[{"maal":"norrønt",`+
					`"ord":"sník"}]}]}`)
				return
			}
			io.WriteString(w, `{}`)
		case "/soga":
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

// Det norske ordet for det danske vinn yver det norske som ser likt ut,
// og av tvo like ord det med same upphavet.
func TestDanishWord(t *testing.T) {
	for _, word := range []string{"Snig", "gvankesnigen"} {
		s := danishBooks(t, true).slaaUpp(context.Background(), word,
			"", "ibsen")
		pl := s.Plator()
		if p := pl[0]; len(pl) != 1 || p.Lemma != "snik" ||
			p.Tyding != "fals" || p.Kjelda != "NAOB" ||
			len(p.Steg) != 2 || p.Steg[0].Ord != "sník" {
			t.Errorf("%s: %+v", word, pl)
		}
		if s.Form != "snik" {
			t.Errorf("%s: forma er %q", word, s.Form)
		}
	}
}

// Ei gamal slaaupp kjenner ikkje /danish, og daa gjeld den gamle vegen.
func TestDanishWithoutRoute(t *testing.T) {
	s := danishBooks(t, false).slaaUpp(context.Background(), "gvelven",
		"", "ibsen")
	if s.Form != "gvelv" || len(s.Lemmas) > 0 {
		t.Errorf("fekk %+v", s)
	}
	// Kjenner ho ordet ikkje, er endingane alt prøvde.
	s = danishBooks(t, true).slaaUpp(context.Background(), "gvelven", "",
		"ibsen")
	if len(s.Kjelder) > 0 {
		t.Errorf("gissa paa %q", s.Form)
	}
}

// Upphavet segjer ikkje klassa, so er grunnordet likt i tvo klassor, lyt
// ordboki hava same upphavet.
func TestChainFits(t *testing.T) {
	kjede := []Kjedeledd{{"norrønt", "gvǫrr", ""}}
	entry := func(origin string) []Ordkjelda {
		return []Ordkjelda{{Kjelde: "naob", Uppslag: []Uppslag{
			{Lemma: "gvør", Upphav: []string{origin}}}}}
	}
	noun := danishLemma{Lemma: "gvør", Class: "namnord"}
	one := []danishLemma{noun}
	two := append(one, danishLemma{Lemma: "gvør", Class: "kjenneord"})
	for i, d := range []struct {
		alle   []danishLemma
		origin string
		vil    bool
	}{
		{one, "", true},
		{two, "", false},
		{two, "av norrønt gvörr", true},
		{one, "av norrønt snurr", false},
	} {
		if chainFits(noun, d.alle, kjede, entry(d.origin)) != d.vil {
			t.Errorf("%d: vilde ha %v", i, d.vil)
		}
	}
}

// I dei gamle utgaavone hev namnord stor bokstav, so «gvill» er eit
// kjenneord. I dei nye kann ein ikkje vita det.
func TestCapitalNouns(t *testing.T) {
	book := func(tekst string) *bok.Bok {
		return &bok.Bok{Maal: "da", Delar: []bok.Del{{Id: "a1",
			Blokker: []*bok.Blokk{{Id: "b1", Slag: bok.Avsnitt,
				Bitar: []bok.Bit{{T: tekst}}}}}}}
	}
	b := &Bibliotek{modell: modellar{
		"old": book("han gav en Gvank og en Snig til Gvolmen"),
		"new": book("han gav en gvank og en snig til gvolmen"),
	}}
	if !b.capitalNouns("old") || b.capitalNouns("new") {
		t.Fatal("tok feil av rettskrivingi")
	}
	tilbod := []string{"namnord", "kjenneord"}
	setning := []string{"han", "er", "gvill"}
	for id, vil := range map[string]string{"old": "kjenneord",
		"new": "namnord"} {
		r := b.danishOrder(slices.Clone(tilbod), tilbod, setning, 2, id)
		if r[0] != vil || len(r) != 2 {
			t.Errorf("%s: %v", id, r)
		}
	}
	// Retningi, og ikkje partiet.
	r := b.danishOrder(tilbod, tilbod, []string{"fra", "højre"}, 1, "new")
	if r[0] != "kjenneord" {
		t.Errorf("højre: %v", r)
	}
	r = b.danishOrder(tilbod, tilbod, []string{"Gvankeløs", "!"}, 0, "new")
	if r[0] != "kjenneord" {
		t.Errorf("-løs: %v", r)
	}
}
