package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// smallest er det minste svaret det løner seg aa pakka. Under det sparar
// ein ingi pakka paa nettet.
var smallest = 1000

// compress pakkar sidone og JSON-svari paa vegen ut, til deim som bed um
// det. Filone under statisk/ er pakka fyrr (assets.go).
func compress(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !acceptsGzip(r) || r.Method == http.MethodHead {
			h.ServeHTTP(w, r)
			return
		}
		z := &zipWriter{ResponseWriter: w}
		defer z.close()
		h.ServeHTTP(z, r)
	})
}

var zippers = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, 5)
	return z
}}

type zipWriter struct {
	http.ResponseWriter
	z       *gzip.Writer
	started bool
}

func (w *zipWriter) WriteHeader(code int) {
	if w.started || code < 200 {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.started = true
	h := w.Header()
	kind, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	if kind == "text/html" || kind == "application/json" {
		h.Add("Vary", "Accept-Encoding")
		if code != http.StatusNoContent &&
			code != http.StatusNotModified &&
			code != http.StatusPartialContent &&
			h.Get("Content-Encoding") == "" && !small(h) {
			h.Del("Content-Length")
			h.Set("Content-Encoding", "gzip")
			w.z = zippers.Get().(*gzip.Writer)
			w.z.Reset(w.ResponseWriter)
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

// small segjer um svaret er stutt. Er lengdi ikkje sett, kann det vera
// langt.
func small(h http.Header) bool {
	n, err := strconv.Atoi(h.Get("Content-Length"))
	return err == nil && n < smallest
}

func (w *zipWriter) Write(b []byte) (int, error) {
	if !w.started {
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", http.DetectContentType(b))
		}
		w.WriteHeader(http.StatusOK)
	}
	if w.z != nil {
		return w.z.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

// FlushError sender det som er skrive til no.
func (w *zipWriter) FlushError() error {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if w.z != nil {
		if err := w.z.Flush(); err != nil {
			return err
		}
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *zipWriter) Flush() { w.FlushError() }

func (w *zipWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *zipWriter) close() {
	if w.z == nil {
		return
	}
	w.z.Close()
	w.z.Reset(io.Discard)
	zippers.Put(w.z)
}
