package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Wikiquote er den tregaste kjelda: han vert spurd um fem utgaavor etter
// kvarandre, for elles segjer Wikimedia 429. Han gjev berre sitat, so
// sida ventar ikkje paa honom. Ho kjem naar dei hine hev svara, og sitati
// vert fyllte inn etterpaa.

// delAttpaa skil dei kjeldone sida ikkje ventar paa, fraa dei hine.
func delAttpaa(valde []kjelde) (raske, attpaa []kjelde) {
	for _, k := range valde {
		if k.attpaa {
			attpaa = append(attpaa, k)
		} else {
			raske = append(raske, k)
		}
	}
	return raske, attpaa
}

// spyrAttpaa spyr fyrst um ordet, og so um grunnformene naar dei hine
// kjeldone hev funne deim.
func spyrAttpaa(ctx context.Context, attpaa []kjelde, ord string,
	grunnformer <-chan []string, naar func(Svar)) []Svar {
	svar := spyrAlleMed(ctx, attpaa, ord, naar)
	select {
	case g := <-grunnformer:
		// andreUmgangen les grunnformene or eit svar. Dette svaret er
		// berre til det, og hev ein feil so ingen spyr det att.
		valde := append([]kjelde{{}}, attpaa...)
		alle := append([]Svar{{Grunnformer: g, Feil: "-"}}, svar...)
		andreUmgangen(ctx, valde, alle, ord, nil)
		return alle[1:]
	case <-ctx.Done():
		return svar
	}
}

func alleGrunnformer(svar []Svar) []string {
	var ut []string
	for _, s := range svar {
		ut = append(ut, s.Grunnformer...)
	}
	return ut
}

// iRekkja set svari i same rekkjefylgja som kjeldone. Ei kjelda som ikkje
// hev svara endaa, er ikkje med.
func iRekkja(valde []kjelde, svar ...Svar) []Svar {
	ut := make([]Svar, 0, len(svar))
	for _, k := range valde {
		for _, s := range svar {
			if s.Kjelde == k.namn {
				ut = append(ut, s)
			}
		}
	}
	return ut
}

// grunnkjeldor kjenner grunnformene. /quotes spyr deim for det.
var grunnkjeldor = []string{"ordbank", "ordbokapi", "naob", "svenska",
	"dansk"}

// QuotesSvar er svaret paa /quotes.
type QuotesSvar struct {
	Ord   string   `json:"ord"`
	Sitat []Sitat  `json:"sitat"`
	Late  []string `json:"late,omitempty"`
}

// quotesVeg gjev sitati som /soga?quotes=0 let vera aa venta paa.
func quotesVeg(tid time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ord := strings.TrimSpace(q.Get("ord"))
		if ord == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		var valde []kjelde
		for _, k := range kjeldor {
			if k.attpaa || finst(grunnkjeldor, k.namn) {
				valde = append(valde, k)
			}
		}
		ctx, stogg := context.WithTimeout(r.Context(),
			fristAv(q.Get("frist"), tid))
		defer stogg()
		svar := spyrAlle(ctx, valde, ord)
		andreSvar(ctx, valde, svar, ord)

		ut := QuotesSvar{Ord: ord, Late: seine(svar)}
		_, attpaa := delAttpaa(valde)
		ut.Sitat = sankaSitat(iRekkja(attpaa, svar...))
		w.Header().Set("Content-Type", jsonSlag)
		json.NewEncoder(w).Encode(ut)
	}
}

// fristAv les ein frist i ms. Han kann korta tidi, aldri lengja henne.
func fristAv(s string, tid time.Duration) time.Duration {
	ms, err := strconv.Atoi(s)
	frist := time.Duration(ms) * time.Millisecond
	if err != nil || ms <= 0 || frist > tid {
		return tid
	}
	return frist
}
