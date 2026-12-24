package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aasen/internal/grunn"
)

// Loggen skal ikkje fortelja kva nokon las eller slo upp.
func TestRequestLog(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /bok/{id}/{del}", func(w http.ResponseWriter,
		r *http.Request) {
		w.Write([]byte(r.PathValue("id")))
	})
	mux.HandleFunc("GET /ord", func(w http.ResponseWriter,
		r *http.Request) {
		http.Error(w, "nei", http.StatusBadGateway)
	})
	mux.HandleFunc("GET /statisk/", http.NotFound)
	var out bytes.Buffer
	was := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(was)
	flags := log.Flags()
	log.SetFlags(0)
	defer log.SetFlags(flags)

	h := grunn.Handler("/bibliotek", logRequests(mux))
	for _, u := range []string{"/bibliotek/bok/dagbok/3?ord=løynd",
		"/bibliotek/ord?ord=løynd", "/bibliotek/statisk/x.css",
		"/bibliotek/løynd"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET",
			strings.ReplaceAll(u, "ø", "%C3%B8"), nil))
	}
	want := "GET /bok/{id}/{del} 200\nGET /ord 502\n" +
		"GET /statisk/ 404\n- 404\n"
	if out.String() != want {
		t.Errorf("fekk\n%s\nvil ha\n%s", out.String(), want)
	}
}
