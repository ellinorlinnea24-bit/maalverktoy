package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fetchFrom(h http.Handler, p string,
	head ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", p, nil)
	for i := 0; i+1 < len(head); i += 2 {
		r.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// Ei fil med rett merke kann gøymast for godt; utan merke lyt ein spyrja.
func TestAssets(t *testing.T) {
	h := http.HandlerFunc(serveAsset)
	p := versioned("/statisk/stil.css")
	if !strings.HasPrefix(p, "/statisk/stil.css?v=") {
		t.Fatal(p)
	}
	w := fetchFrom(h, p, "Accept-Encoding", "gzip, br")
	if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") ||
		w.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("%v", w.Header())
	}
	z, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	css, _ := io.ReadAll(z)
	if !strings.Contains(string(css), `url("garamond.woff2?v=`) {
		t.Error("skrifti hev ikkje merke")
	}
	if w = fetchFrom(h, p); w.Header().Get("Content-Encoding") != "" ||
		w.Body.String() != string(css) {
		t.Error("ikkje den same fili utan pakking")
	}
	for _, old := range []string{"/statisk/stil.css",
		"/statisk/stil.css?v=gamalt"} {
		w = fetchFrom(h, old)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %v", old, w.Code, w.Header())
		}
		if w = fetchFrom(h, old, "If-None-Match",
			w.Header().Get("ETag")); w.Code != 304 {
			t.Errorf("%s: %d, venta 304", old, w.Code)
		}
	}
	if w = fetchFrom(h, "/statisk/finst-ikkje.css"); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}

func TestCompress(t *testing.T) {
	page := strings.Repeat("Kua rauta. ", 200)
	h := compress(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		switch r.URL.Path {
		case "/tom":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotModified)
		case "/api/liten":
			svarJSON(w, "Kua")
		case "/api/stor":
			svarJSON(w, page)
		case "/bilete":
			w.Header().Set("Content-Type", "image/png")
			io.WriteString(w, page)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
			w.(http.Flusher).Flush()
			io.WriteString(w, "Slutt.")
		}
	}))
	w := fetchFrom(h, "/", "Accept-Encoding", "gzip")
	z, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := io.ReadAll(z); string(s) != page+"Slutt." || !w.Flushed {
		t.Errorf("%d byte", len(s))
	}
	w = fetchFrom(h, "/api/stor", "Accept-Encoding", "gzip")
	if w.Header().Get("Content-Encoding") != "gzip" ||
		w.Header().Get("Content-Length") != "" ||
		w.Body.Len() >= len(page) {
		t.Errorf("/api/stor: %v, %d byte", w.Header(), w.Body.Len())
	}
	for _, v := range [][3]string{{"/", "gzip;q=0", "200"},
		{"/bilete", "gzip", "200"}, {"/tom", "gzip", "304"},
		{"/api/liten", "gzip", "200"}} {
		w := fetchFrom(h, v[0], "Accept-Encoding", v[1])
		if w.Header().Get("Content-Encoding") != "" ||
			http.StatusText(w.Code) == "" ||
			w.Code == 304 && w.Body.Len() != 0 {
			t.Errorf("%v: %d %v", v, w.Code, w.Header())
		}
	}
}
