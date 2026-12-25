package grunn

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRein(t *testing.T) {
	for inn, ut := range map[string]string{
		"": "", "/": "", "bibliotek": "/bibliotek",
		"/bibliotek/": "/bibliotek", " /a/b/ ": "/a/b",
	} {
		if g := Rein(inn); g != ut {
			t.Errorf("Rein(%q) = %q, vil ha %q", inn, g, ut)
		}
	}
}

func TestHandler(t *testing.T) {
	var fekk string
	h := Handler("/bibliotek", http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fekk = r.URL.Path
		}))
	for inn, ut := range map[string]string{
		"/bibliotek/":         "/",
		"/bibliotek/del/3":    "/del/3",
		"/del/3":              "/del/3", // framdøra tok grunnen av
		"/bibliotekar/del/3":  "/bibliotekar/del/3",
		"/bibliotek/ord?ord=": "/ord",
	} {
		fekk = ""
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", inn, nil))
		if fekk != ut {
			t.Errorf("%s -> %q, vil ha %q", inn, fekk, ut)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/bibliotek?x=1", nil))
	if w.Code != 301 || w.Header().Get("Location") != "/bibliotek/?x=1" {
		t.Errorf("utan skråstrek: %d %s", w.Code, w.Header())
	}
}
