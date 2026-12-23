package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// Umslaget er ei sida for seg fyre fyrste kapitlet, og kapitli held
// nummeri sine. Hev boki sjølv ei slik sida, er det ho.
func TestCoverPage(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	ute := &bok.Picture{Src: "ute paa.png", Width: 300, Height: 480}
	bilete := &bok.Blokk{Slag: bok.Figure, Picture: ute}
	tekst := func(s string) epub.Kapittel {
		return epub.Kapittel{Tittel: s, Tekst: s, Blokker: []*bok.Blokk{
			{Slag: bok.Avsnitt, Bitar: []bok.Bit{{T: s}}}}}
	}
	inni := tekst("Omslag")
	inni.Blokker = append(inni.Blokker, bilete)
	inni.Cover = true
	k := prøvekatalog(t,
		&epub.Bok{Id: "utanpaa", Tittel: "Katten", Cover: ute,
			Kapittel: []epub.Kapittel{tekst("Ein"), tekst("Two")}},
		&epub.Bok{Id: "inni", Tittel: "Hunden", Cover: ute,
			Kapittel: []epub.Kapittel{inni, tekst("Ein")}},
		&epub.Bok{Id: "skore", Tittel: "Kua", Cover: ute,
			Trimmed:  true,
			Kapittel: []epub.Kapittel{inni, tekst("Ein")}},
		&epub.Bok{Id: "utan", Tittel: "Hesten",
			Kapittel: []epub.Kapittel{tekst("Ein")}})
	x.b.egne.bøker, x.b.egne.etter = k.bøker, k.etter
	x.b.egne.nr.Add(1)

	hev := func(sti string, vil bool, ss ...string) {
		t.Helper()
		w := x.do("GET", sti, owner, "")
		x.want(w, 200)
		for _, s := range ss {
			if strings.Contains(w.Body.String(), s) != vil {
				t.Errorf("%s: %q, vil %v", sti, s, vil)
			}
		}
	}
	const arket = `<main class="cover papir`
	const img = `/bok/utanpaa/img/ute%20paa.png"`
	hev("/bok/utanpaa/cover", true, arket, img, "--ratio:0.625",
		`width="300" height="480"`,
		`/bok/utanpaa/1"`)
	hev("/bok/utanpaa/cover", false, "data-bok=\"utanpaa\" data-del=\"0\"")
	hev("/bok/utanpaa", true, `/bok/utanpaa/cover"`)
	hev("/bok/utanpaa/1", true, `/bok/utanpaa/cover"`, "Ein")
	hev("/bok/utanpaa/1", false, arket)

	x.want(x.do("GET", "/bok/inni/cover", owner, ""), 302)
	hev("/bok/inni/1", true, arket, `data-del="0"`, `id="a1.b2"`)
	hev("/bok/inni/1", false, `/bok/inni/cover"`, `<p class="tekst"`)
	hev("/bok/inni/2", false, arket, `/bok/inni/cover"`)

	hev("/bok/skore/1", true, arket, `src="/bibliotek/bok/skore/front?v=`)
	hev("/offline/skore", true, "/bibliotek/bok/skore/front")
	hev("/offline/inni", false, "/bok/inni/front")

	x.want(x.do("GET", "/bok/utan/cover", owner, ""), 404)
	hev("/bok/utan/1", false, "/cover")
	x.want(x.do("GET", "/bok/utanpaa/cover", friend, ""), 404)

	var m medliste
	w := x.do("GET", "/offline/utanpaa", owner, "")
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"/bibliotek/bok/utanpaa/cover",
		"/bibliotek/bok/utanpaa/img/ute%20paa.png"} {
		if !slices.Contains(m.Sidor, s) {
			t.Errorf("%s er ikkje med utan nett: %v", s, m.Sidor)
		}
	}
}
