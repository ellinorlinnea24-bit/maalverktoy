package main

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// logRequests skriv éi line for kvar førespurnad: tidi (ho set log paa),
// mynsteret vegen svara til, og statusen. Adressa sjølv, spørjestrengen,
// kven det er og kvar dei kjem ifraa stend aldri der, for daa vart
// loggen ei liste yver kva kvar einskild las og slo upp. Førespurnader
// som ikkje kom fram til nokon veg, fær «-».
//
// Stilark og skrifter som gjekk bra, er mange og segjer ingenting. Det
// som gjeng til /api/v1, hev sin eigen logg (apilog.go).
func logRequests(h http.Handler, api *apiLog) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		s := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		h.ServeHTTP(s, r)
		if strings.HasPrefix(r.URL.Path, apiPrefix) {
			api.request(r.Pattern, s.status, start)
			return
		}
		p := r.Pattern // ServeMux set det i r
		if p == "" {
			p = "-"
		}
		if s.status < 400 && strings.HasSuffix(p, " /statisk/") {
			return
		}
		log.Printf("%s %d", p, s.status)
	})
}

// statusWriter hugsar den fyrste statusen.
type statusWriter struct {
	http.ResponseWriter
	status int
	sent   bool
}

func (s *statusWriter) WriteHeader(code int) {
	if !s.sent && code >= 200 {
		s.status, s.sent = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.sent = true
	return s.ResponseWriter.Write(b)
}

// Unwrap er til http.ResponseController.
func (s *statusWriter) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
