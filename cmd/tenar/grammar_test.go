package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"aasen/internal/tekst"
)

// readGrammar er boki sjølv, som ligg i git.
func readGrammar(t *testing.T) *Verk {
	t.Helper()
	raw, err := os.ReadFile("../../bøker/grammatik-sats.json")
	if err != nil {
		t.Fatal(err)
	}
	var blocks []tekst.Blokk
	if err := json.Unmarshal(raw, &blocks); err != nil {
		t.Fatal(err)
	}
	parts := tekst.DelOpp(tekst.Klassifiser(blocks))
	index := tekst.ParagrafIndeks(parts)
	return &Verk{Tittel: "Norſk Grammatik", Delar: parts, Paragraf: index,
		SisteP: høgste(index), Stutt: forkortingar(parts)}
}

func TestAbbreviationList(t *testing.T) {
	full := map[string]string{}
	for _, a := range readGrammar(t).Stutt {
		for _, f := range a.Forms {
			full[f] = a.Tyding
		}
	}
	for form, want := range map[string]string{
		"G. N.": "Gammel Norsk", "jf.": "Jævnfør (til Sammenligning)",
		"m.":      "Maskulinum",
		"Kr.":     "Kristianssands (Stift)", // paa lina til «Kongſp.»
		"Kongsp.": "Kongespeilet. (Konungs Skuggsjaa). Chr. 1848",
		"N. L.": "Norges gamle Love. 1ste Bind, Chr. 1846. — " +
			"2 Bind 1848. — 3 Bind 1849"} {
		if full[form] != want {
			t.Errorf("%s: %q", form, full[form])
		}
	}
	if len(full) < 46 {
		t.Errorf("%d former", len(full))
	}
}

func TestParagraphLink(t *testing.T) {
	v := readGrammar(t)
	for nr, want := range map[string]string{"7": "#p7", "399": "#p399",
		"169": "#p168", // vantar i teksten
		"0":   "", "-3": "", "400": "", "x": "", "": ""} {
		got := v.paragraphLink(nr)
		if want == "" && got != "" || !strings.HasSuffix(got, want) {
			t.Errorf("§ %s: %q", nr, got)
		}
	}
}

// Kvar lesar fær si eigi sida: hylla til eigaren kjem ikkje til ein ven.
func TestGrammarPage(t *testing.T) {
	x := newRig(t)
	x.b.verk.SisteP = "9"
	x.b.verk.Delar[1].Titlar = []tekst.Peikar{{Ankar: "t1-1",
		Tittel: "Bogſtaver", Nivå: 2}}
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=eiga&ord=Katten&tekst=Katten+s%C3%B8v"), 200)

	w := x.do("GET", "/del/1", owner, "")
	x.want(w, 200)
	page := w.Body.String()
	for _, part := range []string{`href="#t1-1">Bogstaver</a>`,
		`rel="prev" href="/bibliotek/del/0"`,
		`rel="next" href="/bibliotek/del/2"`, `class="volume bound`,
		`data-letters="antiqua"`, `class="forfalne"`} {
		if !strings.Contains(page, part) {
			t.Errorf("%s is not in the page", part)
		}
	}
	if n := strings.Count(page, `class="innh`); n != 1 {
		t.Errorf("the contents are there %d times", n)
	}
	if strings.Contains(x.do("GET", "/del/1", friend, "").Body.String(),
		`class="forfalne"`) {
		t.Error("the friend sees the owner's cards")
	}
	x.want(x.do("GET", "/del/4", owner, ""), 404)

	// ei side som stod open fraa fyrr
	w = x.do("GET", "/del/2", owner, "", "HX-Request", "true")
	if w.Header().Get("HX-Redirect") != "/bibliotek/del/2" {
		t.Error("an old page is not sent on")
	}
}

// Kvar § og kvar blokk held namnet sitt i sida: merki og bokmerki heng i
// deim.
func TestGrammarAnchors(t *testing.T) {
	v := readGrammar(t)
	x := newRig(t)
	*x.b.verk = *v
	owner := x.in(ownerID, "Eigar", true)
	id := regexp.MustCompile(` (?:id|data-b)="(a\d+\.b\d+)"`)
	for _, d := range v.Delar {
		w := x.do("GET", strings.TrimPrefix(veg("/del/%d", d.Id),
			grunnSti), owner, "")
		x.want(w, 200)
		seen := map[string]bool{}
		for _, m := range id.FindAllStringSubmatch(w.Body.String(), -1) {
			seen[m[1]] = true
		}
		for _, b := range (sidedata{Verk: v, Aktiv: d}).Vis() {
			if b.Id != "" && !seen[b.Id] {
				t.Errorf("del %d: %s (%s) is gone", d.Id, b.Id, b.Slag)
			}
		}
	}
}
