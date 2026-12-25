package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

// fakeWiktionary svarar for Wiktionary, og tel kvar gong han vert spurd.
func fakeWiktionary(t *testing.T,
	answer func(w http.ResponseWriter, word string)) func(string) int {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var mu sync.Mutex
	asked := map[string]int{}
	s := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			word := r.URL.Query().Get("page")
			if word == "" {
				word = r.URL.Path[1:]
			}
			mu.Lock()
			asked[word]++
			mu.Unlock()
			answer(w, word)
		}))
	// Køen vaknar aldri her: han vilde spyrja den ekte Wiktionary.
	queue := later
	later = &laterQueue{pause: time.Hour}
	rest, api, client := wiktionaryEndepunkt, wiktionaryTekstAPI,
		wiktionaryKlient
	wiktionaryEndepunkt, wiktionaryTekstAPI = s.URL+"/", s.URL+"/"
	wiktionaryKlient = nettklient()
	t.Cleanup(func() {
		s.Close()
		wiktionaryEndepunkt, wiktionaryTekstAPI = rest, api
		wiktionaryKlient = client
		later = queue
	})
	return func(word string) int {
		mu.Lock()
		defer mu.Unlock()
		return asked[word]
	}
}

func askRoute(word string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	wiktionaryRoute(5*time.Second)(w, httptest.NewRequest("GET",
		"/wiktionary?word="+word, nil))
	return w
}

// Same ordet vert spurt um éin gong: samstundes, etterpaa, og naar det
// ikkje finst. «Polish» og «polish» er tvo ord.
func TestWiktionaryAskedOnce(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	asked := fakeWiktionary(t, func(w http.ResponseWriter, word string) {
		time.Sleep(30 * time.Millisecond)
		if word == "blurf" {
			http.NotFound(w, nil)
			return
		}
		w.Write([]byte(`{"en":"` + word + `"}`))
	})
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := askRoute("polish"); w.Code != http.StatusOK {
				t.Error(w.Code)
			}
		}()
	}
	wg.Wait()
	for range 2 {
		for word, want := range map[string]string{
			"polish": `{"en":"polish"}`,
			"Polish": `{"en":"Polish"}`, "blurf": ""} {
			w := askRoute(word)
			if w.Body.String() != want || (want == "") !=
				(w.Code == http.StatusNoContent) {
				t.Error(word, w.Code, w.Body)
			}
		}
	}
	for _, word := range []string{"polish", "Polish", "blurf"} {
		if n := asked(word); n != 1 {
			t.Errorf("%s: spurt %d gonger", word, n)
		}
	}
}

// Etter 429 vert ingen spurd, og ordet er ikkje gøymt som ukjent.
func TestWiktionaryTooMany(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	asked := fakeWiktionary(t, func(w http.ResponseWriter, _ string) {
		w.Header().Set("Retry-After", "36")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	for _, word := range []string{"kettle", "kettle", "stove"} {
		w := askRoute(word)
		if w.Code != http.StatusServiceUnavailable {
			t.Error(word, w.Code)
		}
	}
	if asked("kettle") != 1 || asked("stove") != 0 {
		t.Error(asked("kettle"), asked("stove"))
	}
	later.Lock()
	defer later.Unlock()
	if n := len(later.waiting); n != 2 { // og dei vert henta seinare
		t.Errorf("%d ord i køen: %v", n, later.waiting)
	}
}

// Ein feil med 200 er ikkje «finst ikkje», og ei side til «I» som ligg
// under «i» fraa fyrr, vert henta paa nytt.
func TestWiktionaryPage(t *testing.T) {
	body := `{"error":{"code":"ratelimited"}}`
	asked := fakeWiktionary(t, func(w http.ResponseWriter, _ string) {
		w.Write([]byte(body))
	})
	ctx := context.Background()
	if _, err := wiktionaryParse(ctx, "i"); err == nil {
		t.Error("ratelimited er gøymt som eit svar")
	}
	old, err := bufferFil("wiktionary", "i")
	if err != nil {
		t.Fatal(err)
	}
	const capital = `{"parse":{"title":"I"}}`
	if err := os.WriteFile(old, []byte(capital), 0o644); err != nil {
		t.Fatal(err)
	}
	body = `{"parse":{"title":"i"}}`
	for range 2 {
		s, err := wiktionaryParse(ctx, "i")
		if err != nil || s.Parse.Title != "i" {
			t.Fatal(s, err)
		}
	}
	body = `{"error":{"code":"missingtitle"}}`
	for range 2 {
		if _, err := wiktionaryParse(ctx, "blurf"); err != nil {
			t.Error(err)
		}
	}
	if asked("i") != 2 || asked("blurf") != 1 {
		t.Error(asked("i"), asked("blurf"))
	}
}
