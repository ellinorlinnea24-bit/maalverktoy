package main

// Grammatikken er ei open bok som dei andre. Reiskapen hans stend øvst i
// innhaldslista, under namnet paa boki: Fraktur eller Antiqua, og feltet
// som gjeng til ein paragraf (malar/topp.html, statisk/lesar.js).

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"aasen/internal/tekst"
)

// Forkorting er ei oppføring frå «Forklaring af nogle Forkortninger».
type Forkorting struct {
	Stikkord string `json:"-"`
	Tyding   string `json:"full"`
	// Forms er slik ho stend i teksten: «Jf.» og «jf.».
	Forms []string `json:"forms"`
}

type sidedata struct {
	Verk  *Verk
	Aktiv tekst.Del
	Topp  toppdata
}

// Førre og Neste gjev delen før og etter den aktive, og nil i endane.
func (d sidedata) Førre() *tekst.Del { return d.granne(-1) }
func (d sidedata) Neste() *tekst.Del { return d.granne(1) }

func (d sidedata) granne(steg int) *tekst.Del {
	i := d.Aktiv.Id + steg
	if i < 0 || i >= len(d.Verk.Delar) {
		return nil
	}
	return &d.Verk.Delar[i]
}

// grammarRoutes ligg i ruter, so kvar lesar fær si eigi hylla, sine kort
// og sitt bokmerke paa sidone.
func (b *Bibliotek) grammarRoutes(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any), g base) {
	mux.HandleFunc("GET /del/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id < 0 || id >= len(b.verk.Delar) {
			http.NotFound(w, r)
			return
		}
		// Ei side fraa fyrr 24. desember 2026 hentar delane med htmx, og
		// lyt lasta heile sida. Kann ut naar ingen hev slike opne.
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", g.veg("/del/%d", id))
			return
		}
		side := sidedata{Verk: b.verk, Aktiv: b.verk.Delar[id],
			Topp: b.topp(grammatikkId, id)}
		side.Topp.LastParagraph = b.verk.SisteP
		side.Topp.Headings = side.Aktiv.Titlar
		vis(w, "side.html", side)
	})

	// Hopp til ein paragraf utan å vite kva bolk han står i. Feltet i
	// innhaldslista sender talet som ?nr= naar skriptet er burte.
	jump := func(w http.ResponseWriter, r *http.Request) {
		nr := r.PathValue("nr")
		if nr == "" {
			nr = strings.TrimSpace(r.URL.Query().Get("nr"))
		}
		to := b.verk.paragraphLink(nr)
		if to == "" {
			http.Error(w, "fann ingen § "+nr, http.StatusNotFound)
			return
		}
		http.Redirect(w, r, g.veg(to), http.StatusSeeOther)
	}
	mux.HandleFunc("GET /paragraf", jump)
	mux.HandleFunc("GET /paragraf/{nr}", jump)
}

// paragraphLink er adressa til § nr, fraa roti av biblioteket. Nokre faa
// vantar i teksten (169 og 196); daa er det paragrafen fyre, der han
// skulde ha stade. Tom naar talet er utanfor boki.
func (v *Verk) paragraphLink(nr string) string {
	n, err := strconv.Atoi(nr)
	last, _ := strconv.Atoi(v.SisteP)
	if err != nil || n > last {
		return ""
	}
	for ; n > 0; n-- {
		if del, ok := v.Paragraf[strconv.Itoa(n)]; ok {
			return fmt.Sprintf("/del/%d#p%d", del, n)
		}
	}
	return ""
}

// shortKeys er former boki nyttar attaat dei som stend i lista hennar.
var shortKeys = map[string][]string{
	"Adj.":              {"Adj.", "adj."},
	"Akk.":              {"Akk.", "akk."},
	"Bst. F.":           {"Bst. F.", "bst. F."},
	"Jf.":               {"Jf.", "jf."},
	"Mask. (eller: m.)": {"Mask.", "mask.", "m."},
	"Ubst. F.":          {"Ubst. F.", "ubst. F."},
}

// reKey er ei oppføring i lista: «Ang. — Angelſachſiſk.»
var reKey = regexp.MustCompile(`^(\S[^—]{0,24}?) — (.+)$`)

// reTwo: «Kongſp.» og «Kr.» stend paa same lina i skanningi.
var reTwo = regexp.MustCompile(`\.([A-ZÆØÅ][a-zæøåſ]*\.) — `)

func isKey(b tekst.Blokk) bool { return b.Slag == tekst.Oppslag }

// forkortingar plukkar ut lista boka sjølv gjev i «Forklaring af nogle
// Forkortninger», so ei forkorting i teksten kan slaaast upp som eit ord.
func forkortingar(delar []tekst.Del) []Forkorting {
	var ut []Forkorting
	add := func(key, full string) {
		key = rundS(key)
		forms := shortKeys[key]
		if forms == nil {
			forms = []string{key}
		}
		ut = append(ut, Forkorting{Stikkord: key, Forms: forms,
			Tyding: strings.TrimSuffix(rundS(full), ".")})
	}
	for _, d := range delar {
		if !slices.ContainsFunc(d.Blokker, isKey) {
			continue
		}
		for _, b := range d.Blokker {
			key, full := b.Nummer, b.Tekst()
			if !isKey(b) {
				// Dei lengste stend som vanlege avsnitt.
				m := reKey.FindStringSubmatch(full)
				if m == nil {
					continue
				}
				key, full = m[1], m[2]
			}
			if m := reTwo.FindStringSubmatchIndex(full); m != nil {
				add(full[m[2]:m[3]], full[m[1]:])
				full = full[:m[2]]
			}
			add(key, full)
		}
	}
	return ut
}
