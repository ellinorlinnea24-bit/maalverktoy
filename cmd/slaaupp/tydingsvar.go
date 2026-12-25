package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Tydingane som JSON, for lesaren i cmd/tenar.
//
//	GET /tyding?ord=juletræet
//	GET /tyding?ord=bok&kjelder=aasen,ordbank
//	GET /tyding?ord=bok&frist=4000   (ms; det som er klart daa)
//	GET /tyding?ord=bok&articles=0   (hent ingen dansk artikkel)
//	GET /tyding?ord=bok&articles=later   (dei kjem sist i køen)
//
// Same soknaden som /sok, men berre fyrste og andre umgangen: kvar
// kjelda svarar, og dei som kom tome att, spyr me um att under
// grunnformerne (juletræet -> juletræ). Matrisone, knippone og den
// norrøne umgangen er for sida til ordboki, og vert ikkje gjorde.

// TydingSvar er heile svaret.
type TydingSvar struct {
	Ord     string        `json:"ord"`
	Kjelder []TydingKjeld `json:"kjelder"`
	// Late er kjeldone som ikkje rakk aa svara. Er ho ikkje tom, kann
	// det løna seg aa spyrja att seinare.
	Late []string `json:"late,omitempty"`
}

// TydingKjeld er det éi kjelda sa.
type TydingKjeld struct {
	Kjelde  string          `json:"kjelde"`
	Tittel  string          `json:"tittel"`
	Lenkja  string          `json:"lenkja,omitempty"`
	Ms      int64           `json:"ms,omitempty"`
	Uppslag []TydingUppslag `json:"uppslag,omitempty"`
	// Linor er bolkane kjelda skreiv, for dei kjeldone som ikkje
	// hev strukturerte uppslag.
	Linor []string `json:"linor,omitempty"`
}

// TydingUppslag er eitt uppslagsord hjaa kjelda.
type TydingUppslag struct {
	Lemma    string   `json:"lemma"`
	Klassa   string   `json:"klassa,omitempty"`
	Kjoen    string   `json:"kjoen,omitempty"`
	Tydingar []string `json:"tydingar,omitempty"`
	// Doeme er dømi til kvar tyding, i same rekkja. Tom naar ingi hev.
	Doeme  [][]string `json:"doeme,omitempty"`
	Upphav []string   `json:"upphav,omitempty"`
	Lenkja string     `json:"lenkja,omitempty"`
	// Ordbok er namnet paa boki sjølv: ordbokapi er tri av deim.
	Ordbok string `json:"ordbok,omitempty"`
}

const jsonSlag = "application/json; charset=utf-8"

func tydingVeg(tid time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ord := strings.TrimSpace(q.Get("ord"))
		if ord == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		valde, err := veljKjeldor(q.Get("kjelder"),
			q.Get("utan-nett") != "")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// frist (ms) kortar tidsgrensa for dette uppslaget: lesaren vil
		// heller ha det som er klart enn venta paa ei treg kjelda.
		ctx, stogg := context.WithTimeout(r.Context(),
			fristAv(q.Get("frist"), tid))
		defer stogg()
		ctx = articlesParam(ctx, q)
		svar := spyrAlle(ctx, valde, ord)
		andreSvar(ctx, valde, svar, ord)

		ut := TydingSvar{Ord: ord, Kjelder: []TydingKjeld{},
			Late: seine(svar)}
		for _, s := range svar {
			if k, ok := tydingKjeld(s); ok {
				ut.Kjelder = append(ut.Kjelder, k)
			}
		}
		w.Header().Set("Content-Type", jsonSlag)
		if err := json.NewEncoder(w).Encode(ut); err != nil {
			log.Println("tyding:", err)
		}
	}
}

// numbered segjer um lina er den fyrste tydingi i ein bolk.
func numbered(line string) bool { return strings.HasPrefix(line, "1. ") }

// tydingKjeld gjer eitt Svar um; ok er false naar kjelda ikkje fann
// noko.
func tydingKjeld(s Svar) (TydingKjeld, bool) {
	k := TydingKjeld{Kjelde: s.Kjelde, Tittel: s.Tittel,
		Lenkja: s.Lenkja, Ms: s.Millisekund}
	for _, u := range s.Uppslag {
		tu := TydingUppslag{Lemma: u.Lemma, Kjoen: normkjoen(u.Kjoen),
			Lenkja: u.Lenkja, Ordbok: u.Kjelde}
		if u.Klassa != klasseUkjend {
			tu.Klassa = u.Klassa.namn()
		}
		var some bool
		for _, t := range u.Tydingar {
			if t.Tekst != "" {
				tu.Tydingar = append(tu.Tydingar, t.Tekst)
				tu.Doeme = append(tu.Doeme,
					append([]string{}, t.Doeme...))
				some = some || len(t.Doeme) > 0
			}
		}
		if !some {
			tu.Doeme = nil
		}
		for _, up := range u.Upphav {
			if up.Tekst != "" {
				tu.Upphav = append(tu.Upphav, up.Tekst)
			}
		}
		if len(tu.Tydingar) > 0 || len(tu.Upphav) > 0 {
			k.Uppslag = append(k.Uppslag, tu)
		}
	}
	// Wiktionary gjev upphavet som eit uppslag og tydingi berre som liner.
	// Hev ingi av uppslagi ei tyding, er linone med ho med attaat.
	if !slices.ContainsFunc(k.Uppslag, func(u TydingUppslag) bool {
		return len(u.Tydingar) > 0
	}) {
		for _, b := range s.Bolkar {
			if b.Nemner || len(k.Uppslag) > 0 &&
				!slices.ContainsFunc(b.Linor, numbered) {
				continue
			}
			if b.Yverskrift != "" {
				k.Linor = append(k.Linor, b.Yverskrift)
			}
			k.Linor = append(k.Linor, b.Linor...)
		}
	}
	return k, len(k.Uppslag) > 0 || len(k.Linor) > 0
}
