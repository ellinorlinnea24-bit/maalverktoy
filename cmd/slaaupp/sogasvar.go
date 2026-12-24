package main

// /soga: upphavet, bøygningsmatrisone og sitati for eitt ord, som JSON.
// Det same /sok teiknar som HTML, for lesaren i cmd/tenar, som set det
// i si eigi sats.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// SogaSvar er svaret paa /soga.
type SogaSvar struct {
	Ord      string      `json:"ord"`
	Upphav   []Etymologi `json:"upphav"`
	Matriser []Matrise   `json:"matriser"`
	Sitat    []Sitat     `json:"sitat"`
	// Late er kjeldone som ikkje rakk aa svara.
	Late []string `json:"late,omitempty"`
}

func sogaVeg(tid time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ord := strings.TrimSpace(q.Get("ord"))
		if ord == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		valde, err := veljKjeldor("", q.Get("utan-nett") != "")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Den som set quotes=0, hentar resten av sitati or /quotes.
		if q.Get("quotes") == "0" {
			valde, _ = delAttpaa(valde)
		}
		// Yver nettet gjev ISLEX berre jamningar, og dei er ikkje med
		// her. Er han burte, skal ikkje svaret vera «late» for det.
		if _, base := finnIslexBase(); !base {
			valde = slices.DeleteFunc(valde, func(k kjelde) bool {
				return k.namn == "islex"
			})
		}
		ctx, stogg := context.WithTimeout(r.Context(),
			fristAv(q.Get("frist"), tid))
		defer stogg()
		ctx = articlesParam(ctx, q)

		jamfor := strings.TrimSpace(q.Get("jamfor"))
		knippen, _ := finnKnippe(ord, jamfor)
		svar := spyrAlle(ctx, valde, ord)
		andreSvar(ctx, valde, svar, ord)
		knippeUmgangen(ctx, valde, svar, ord, knippen)
		norroentUmgangen(ctx, valde, svar, ord)

		ut := SogaSvar{
			Ord:      ord,
			Upphav:   byggEtymologiar(ctx, ord, svar),
			Matriser: byggMatriser(ord, jamfor, sankaUppslag(svar), knippen),
			Sitat:    sankaSitat(svar),
			Late:     seine(svar),
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(ut)
	}
}
