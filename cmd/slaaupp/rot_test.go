package main

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"aasen/internal/grunn"
)

// Sida er den same under /ordbok og paa rota av ei eigi adressa: alle
// lenkjone er rekna fraa henne sjølv.
func TestSidaUtanStig(t *testing.T) {
	mux, err := vegar(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	fraaRota := regexp.MustCompile(
		`(?:href|src|action)=["']?/|url\(["']?/|['"]/(?:strom|ordbok)`)
	var fyrst string
	for _, sti := range []string{"/ordbok/", "/"} {
		w := httptest.NewRecorder()
		grunn.Handler("/ordbok", mux).ServeHTTP(w,
			httptest.NewRequest("GET", sti, nil))
		s := w.Body.String()
		if w.Code != 200 || !strings.Contains(s, `'strom?ord='`) {
			t.Fatalf("%s: %d", sti, w.Code)
		}
		if l := fraaRota.FindString(s); l != "" {
			t.Errorf("%s: %q byrjar paa rota", sti, l)
		}
		if fyrst == "" {
			fyrst = s
		} else if s != fyrst {
			t.Errorf("%s er ulik", sti)
		}
	}
}
