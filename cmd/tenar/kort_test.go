package main

import (
	"math/rand"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aasen/internal/drill"
	"aasen/internal/tei"
)

const prøvestykke = `<TEI><teiHeader/><text><front><castList>
<castItem sameAs="#ola"><role>OLA</role></castItem>
<castItem sameAs="#kari"><role>KARI</role></castItem></castList></front>
<body><div><head>AKT</head><sp who="#ola"><speaker>OLA</speaker>
<p>Kua er borte.</p></sp><sp who="#kari"><speaker>KARI</speaker>
<p>Ho er attkomi.</p></sp></div></body></text></TEI>`

func prøvebibliotek(t *testing.T, kort string) *Bibliotek {
	t.Helper()
	m := t.TempDir()
	os.WriteFile(filepath.Join(m, "prøve.xml"), []byte(prøvestykke),
		0o644)
	if _, err := tei.LesMappe(m); err != nil {
		t.Fatal(err)
	}
	return nyttBibliotek(&Verk{}, m, "", "", kort)
}

// Gamle kort kjem yver i loggen med nye id-ar og med det dei hev lært.
func TestFlyttKort(t *testing.T) {
	m := t.TempDir()
	skriv := func(namn, s string) {
		os.WriteFile(filepath.Join(m, namn), []byte(s), 0o644)
	}
	skriv("kortstokk.json", `{"replikk/prøve/2":{"slag":"replikk",
"bok":"prøve","nr":2,"tekst":"Ho er attkomi.","kven":"kari",
"skapt":"2026-05-01T10:00:00+02:00"},"ord/prøve/kua":{"slag":"ord",
"bok":"prøve","nr":1,"ord":"Kua","tekst":"Kua er borte.",
"skapt":"2026-05-01T11:00:00+02:00"}}`)
	skriv("svar.jsonl", strings.ReplaceAll(
		`{"time":"2026-05-01T12:00:00+02:00","id":"replikk/prøve/2",
"rett":true,"valt":"KARI","millis":900}`, "\n", "")+"\n")
	for range 2 { // andre gongen or loggen
		prøvebibliotek(t, m).kort.Look(func(s *drill.State) {
			if len(s.Info) != 2 || s.Progress.Stars != 1 {
				t.Errorf("%d kort, %+v", len(s.Info),
					s.Progress)
			}
			c := s.Info["line:prøve:a1.b2"]
			if c.Answer != "Kari" ||
				s.Cards["line:prøve:a1.b2"].Reps != 1 {
				t.Errorf("%+v", c)
			}
			if s.Info["word:prøve:kua"].Block != "a1.b1" {
				t.Errorf("%+v", s.Info)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(m, "kortstokk.json")); err != nil {
		t.Error("den gamle fila er burte")
	}
}

// Ei fil som ikkje let seg lesa, vert ikkje til ein tom kortstokk.
func TestFlyttSkaddeKort(t *testing.T) {
	m := t.TempDir()
	os.WriteFile(filepath.Join(m, "kortstokk.json"), []byte("{sk"), 0o644)
	b := prøvebibliotek(t, m)
	c := Kort{Id: "word:prøve:kua", Bok: "prøve", Ord: "kua",
		Tekst: "Kua", Svar: "kua"}
	if b.kort.leggTil(c, time.Now()) == nil {
		t.Error("skreiv attmed ei skadd fil")
	}
	if _, err := os.Stat(filepath.Join(m, drill.LogFile)); err == nil {
		t.Error("loggen vart laga")
	}
}

// Eit kort fraa fyrr hev namnet i versalar. Svaret i loggen lyt vera det
// same, og knappane skal ikkje syna den same rolla tvo gonger.
func TestOldAnswerInCapitals(t *testing.T) {
	s := prøvebibliotek(t, t.TempDir()).etter["prøve"]
	r := rand.New(rand.NewSource(1))
	seen := map[string]bool{}
	for _, v := range rolleval(s, "KARI", r) {
		if v.Rett && (v.Tekst != "KARI" || v.Namn != "Kari") {
			t.Errorf("%+v", v)
		}
		n := strings.ToLower(v.Tekst)
		if seen[n] || !v.Rett && v.Tekst == "KARI" {
			t.Errorf("tvo gonger: %+v", v)
		}
		seen[n] = true
	}
}

func TestSpursmaalOgSvar(t *testing.T) {
	b := prøvebibliotek(t, t.TempDir())
	r := httptest.NewRequest("POST", "/kort", strings.NewReader(
		url.Values{"slag": {"replikk"}, "bok": {"prøve"},
			"nr": {"2"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Cookie", "tenar-tz=-240")
	c, ok := b.nyttKort(r)
	if !ok || c.Id != "line:prøve:a1.b2" || c.Svar != "Kari" {
		t.Fatalf("%v %+v", ok, c)
	}
	if err := b.kort.leggTil(c, lesartid(r)); err != nil {
		t.Fatal(err)
	}
	if _, o := lesartid(r).Zone(); o != -4*3600 {
		t.Errorf("sona er %d", o)
	}
	sp := b.neste()
	rette := 0
	for _, v := range sp.Val {
		if v.Rett {
			rette++
		}
	}
	if sp.Fyre != "Ho er attkomi." || len(sp.Val) != 2 || rette != 1 {
		t.Errorf("%+v", sp)
	}
}
