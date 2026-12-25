package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Radene kjem i same rekkja som i fila, og store bokstavar er like smaa.
func TestTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ord.tsv")
	if _, err := tableOf(path, tsvRows(2), 0); err == nil {
		t.Fatal("ei fil som vantar, er ikkje eit svar")
	}
	err := os.WriteFile(path, []byte("Gvo\t1\nhus\t2\ngvo\t3\nskeiv\n"+
		"GVO\t4\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	tb, err := tableOf(path, tsvRows(2), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range tb.find(0, "gvO") {
		got = append(got, tb.row(i)[1])
	}
	if !slices.Equal(got, []string{"1", "3", "4"}) {
		t.Error(got)
	}
	if r := tb.find(1, "2"); len(r) != 1 || tb.row(r[0])[0] != "hus" {
		t.Error(r)
	}
	if r := tb.find(0, "skeiv"); r != nil {
		t.Error("ei rad utan nok felt er med:", r)
	}
}

// Svarar tenaren 429, tegjer klienten so lenge som han vart beden um.
func TestQuietAfterTooMany(t *testing.T) {
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			asked++
			w.Header().Set("Retry-After", "1")
			if asked == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
			}
		}))
	defer s.Close()
	k := nettklient()
	get := func() (int, error) {
		req, _ := http.NewRequestWithContext(context.Background(),
			"GET", s.URL, nil)
		r, err := k.Do(req)
		if err != nil {
			return 0, err
		}
		r.Body.Close()
		return r.StatusCode, nil
	}
	if n, _ := get(); n != http.StatusTooManyRequests {
		t.Fatal(n)
	}
	if _, err := get(); !errors.Is(err, errQuiet) || asked != 1 {
		t.Errorf("%v, spurd %d gonger", err, asked)
	}
	time.Sleep(1100 * time.Millisecond)
	if n, err := get(); n != http.StatusOK {
		t.Error(n, err)
	}
}

func TestRetryAfter(t *testing.T) {
	for v, want := range map[string]time.Duration{"36": 36 * time.Second,
		"": usualQuiet, "tull": usualQuiet, "0": time.Second,
		"99999": mostQuiet} {
		if d := retryAfter(http.Header{"Retry-After": {v}}); d != want {
			t.Errorf("%q: %v", v, d)
		}
	}
}
