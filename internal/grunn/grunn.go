// Package grunn let ein tenar liggja under ein stig bak ei framdør,
// t.d. tenar under /bibliotek og slaaupp under /ordbok.
//
// Tenaren registrerer vegane sine som før, fraa «/». Handler tek
// grunnstigen av adressa paa veg inn, og Veg set han paa att paa veg
// ut, i lenkjor, omdirigeringar og JS. Tom grunn er det same som før.
package grunn

import (
	"net/http"
	"strings"
)

// Rein gjer «bibliotek/», «/bibliotek/» og «/bibliotek» til
// «/bibliotek», og «/» og «» til «».
func Rein(g string) string {
	g = strings.Trim(strings.TrimSpace(g), "/")
	if g == "" {
		return ""
	}
	return "/" + g
}

// Veg set grunnstigen framfor ein stig som byrjar med «/».
func Veg(g, sti string) string { return g + sti }

// Handler tek grunnstigen av adressa fyrr h fær ho.
//
// Framdøra kann anten senda stigen vidare som han er
// (/bibliotek/del/3) eller ta grunnen av sjølv (/del/3); begge gjeng.
// Berre grunnen, utan skråstrek (/bibliotek), vert sendt vidare til
// /bibliotek/, so relative adresser i sida peikar rett.
func Handler(g string, h http.Handler) http.Handler {
	if g == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sti := r.URL.Path
		if sti == g {
			mål := g + "/"
			if r.URL.RawQuery != "" {
				mål += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, mål, http.StatusMovedPermanently)
			return
		}
		if rest, ok := strings.CutPrefix(sti, g+"/"); ok {
			r2 := new(http.Request)
			*r2 = *r
			u := *r.URL
			u.Path = "/" + rest
			u.RawPath = ""
			r2.URL = &u
			r = r2
		}
		h.ServeHTTP(w, r)
	})
}
