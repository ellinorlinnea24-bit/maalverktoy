package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exampleBooks hev «gvelv» i tvo av ordbøkene til ordbokapi.
func exampleBooks(t *testing.T) *Bibliotek {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path != "/tyding" {
			io.WriteString(w, `{"ord":"gvelv"}`)
			return
		}
		io.WriteString(w, `{"kjelder":[{"kjelde":"ordbokapi","uppslag":[`+
			`{"lemma":"gvelv","klassa":"namnord","ordbok":`+
			`"Nynorskordboka","tydingar":["ein","to","tre","fire"],`+
			`"doeme":[["a1","a2","a3"],[],["c1"],["d1"]]},`+
			`{"lemma":"gvelv","klassa":"namnord","ordbok":`+
			`"Norsk Ordbok","tydingar":["fem"]}]}]}`)
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

// The data has everything; the card has room for less.
func TestExamples(t *testing.T) {
	b := exampleBooks(t)
	_, l := askWhole(t, b, `{"lang":"nn","form":"gvelv"}`)
	got, _ := json.Marshal(l.Entries)
	want := `[{"src":"ordbokapi","dictionary":"Nynorskordboka",` +
		`"lemma":"gvelv","class":"namnord",` +
		`"senses":["ein","to","tre","fire"],` +
		`"examples":[["a1","a2","a3"],[],["c1"],["d1"]],"count":4},` +
		`{"src":"ordbokapi","dictionary":"Norsk Ordbok",` +
		`"lemma":"gvelv","class":"namnord","senses":["fem"],"count":1}]`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	s, _ := b.minne.hent("nn|gvelv")
	shown := s.Kjelder[0].Shown()
	if len(shown) != 1 || !s.Kjelder[0].Several() {
		t.Fatalf("shown: %+v", shown)
	}
	raatt, _ := json.Marshal(shown[0].Meanings())
	if string(raatt) != `[{"Text":"ein","Examples":["a1","a2"]},`+
		`{"Text":"to","Examples":[]},{"Text":"tre","Examples":["c1"]}]` {
		t.Errorf("card: %s", raatt)
	}
	if p := s.Plator()[0]; strings.Join(p.Examples, " ") != "a1 a2" {
		t.Errorf("plate: %+v", p)
	}
}

// A word saved before the examples is shown as it is, and a touch gets
// them. Other words that are saved keep still.
func TestSavedWordsGetExamples(t *testing.T) {
	for _, utg := range []string{"8", "9"} {
		dir := t.TempDir()
		entry := func(src string) string {
			return `{"Ord":"gvelv","Utg":` + utg + `,"Kjelder":[{"kjelde":"` +
				src + `","uppslag":[{"lemma":"gvelv","klassa":"namnord",` +
				`"tydingar":["ein"],"tal":4}]}],"Kjede":[{"Maal":"norrønt",` +
				`"Ord":"hvelfr"}]}`
		}
		err := os.WriteFile(filepath.Join(dir, "uppslag.json"),
			[]byte(`{"nn|gvelv":`+entry("ordbokapi")+`,"en|gvelv":`+
				entry("wiktionary")+`}`), 0o600)
		if err != nil {
			t.Fatal(err)
		}
		b := exampleBooks(t)
		b.minne = lesMinne(dir)
		if s, _ := b.minne.hent("en|gvelv"); !s.heil() {
			t.Error("a foreign word is asked for again")
		}
		f := ordform{"nn", "gvelv"}
		if s, _ := b.minne.hent("nn|gvelv"); !f.line(s).Late {
			t.Error("the phone does not know that there is more")
		}
		_, l := askWhole(t, b, `{"lang":"nn","form":"gvelv"}`)
		if len(l.Entries) != 2 || len(l.Entries[0].Examples) != 4 {
			t.Errorf("after a touch: %+v", l)
		}
		if s, _ := b.minne.hent("nn|gvelv"); !s.heil() {
			t.Error("still late after the touch")
		}
	}
}

// «Manden min» er eigeordet.
func TestPossessiveFirst(t *testing.T) {
	l := ownWordFirst("Mine", []danishLemma{{Lemma: "jeg",
		Class: "pronomen"}, {Lemma: "mine", Class: "namnord"},
		{Lemma: "min", Class: "pronomen"}})
	if l[0].Lemma != "min" || l[1].Lemma != "jeg" {
		t.Errorf("%+v", l)
	}
	b := &Bibliotek{}
	r := b.danishOrder([]string{"pronomen", "determinativ"},
		[]string{"pronomen", "determinativ"},
		[]string{"Manden", "min", "drak"}, 1, "x")
	if r[0] != "determinativ" {
		t.Errorf("%v", r)
	}
	l = ownWordFirst("de", []danishLemma{{Lemma: "den"}, {Lemma: "De"},
		{Lemma: "de"}})
	if l[0].Lemma != "de" || l[2].Lemma != "De" {
		t.Errorf("%+v", l)
	}
	r = b.danishOrder([]string{"determinativ", "pronomen"},
		[]string{"pronomen", "determinativ"}, []string{"de"}, 0, "x")
	if r[0] != "pronomen" {
		t.Errorf("%v", r)
	}
}

// Nynorsk «de» er «dykk». I ei dansk bok er det «dei».
func TestSmallWordsFollowTheBook(t *testing.T) {
	const raatt = `{"ord":"de","upphav":[{"klassa":"pronomen",
		"rot":{"maal":"norrønt","ord":"þér"},"linor":[
		{"maal":"nynorsk","kjelda":"N","tekst":"norrønt þér ‘de to’"},
		{"maal":"NAOB","kjelda":"NAOB","tekst":"av norrønt þeir"}]},
		{"klassa":"determinativ","rot":{"maal":"norrønt","ord":"þeir",
		"eldre":[{"maal":"urgermansk","ord":"*þai"}]}}],
		"matriser":[{"klassa":"pronomen","kolonnor":[{"maal":"nynorsk"},
		{"maal":"bokmål"}],"radar":[
		{"bolk":"bøygning","namn":"nominativ","ruter":[{"tekst":"de"},
		{"tekst":"de"}]},
		{"bolk":"bøygning","namn":"akkusativ","ruter":[{"tekst":"dykk"},
		{"tekst":"dem"}]}]}]}`
	var svar sogaSvar
	if err := json.Unmarshal([]byte(raatt), &svar); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"ibsen", "de dem þeir *þai"},
		{"nb", "de dem þeir *þai"}, {"nn", "de dykk þér"}} {
		s := byggSoga(svar.forBook(c[0]))
		got := s.Boygning[0].Former
		for _, l := range s.Upphav[0].Stamme {
			got = append(got, l.Ord)
		}
		if g := strings.Join(got, " "); g != c[1] {
			t.Errorf("%s: %q", c[0], g)
		}
		if c[0] != "nn" && len(s.Upphav[0].Notar) > 0 &&
			s.Upphav[0].Notar[0].Kjelda == "N" {
			t.Errorf("%s: the nynorsk note is still there", c[0])
		}
	}
	// NAOB has not answered yet: no origin beats the wrong one.
	svar.Late = []string{"naob"}
	svar.Upphav = svar.Upphav[:1]
	svar.Upphav[0].Linor = svar.Upphav[0].Linor[:1]
	if s := byggSoga(svar.forBook("ibsen")); len(s.Upphav) != 0 {
		t.Errorf("late: %+v", s.Upphav)
	}
	if s := byggSoga(svar.forBook("nn")); len(s.Upphav) != 1 {
		t.Errorf("late, nynorsk: %+v", s.Upphav)
	}
	m := norseIn.FindStringSubmatch("norrønt nominativ og akkusativ hann")
	if m == nil || m[1] != "hann" {
		t.Errorf("%q", m)
	}
}

func TestBokmaalEntriesFirst(t *testing.T) {
	k := bokmaalEntriesFirst([]Ordkjelda{{Uppslag: []Uppslag{
		{Klassa: "namnord", Ordbok: "A"},
		{Klassa: "pronomen", Ordbok: "Norsk Ordbok"},
		{Klassa: "namnord", Ordbok: "Bokmålsordboka"},
		{Klassa: "pronomen", Ordbok: "Bokmålsordboka"}}}})
	var got []string
	for _, u := range k[0].Uppslag {
		got = append(got, u.Klassa+" "+u.Ordbok)
	}
	if s := strings.Join(got, ", "); s != "namnord Bokmålsordboka, "+
		"pronomen Bokmålsordboka, namnord A, "+
		"pronomen Norsk Ordbok" {
		t.Error(s)
	}
}
