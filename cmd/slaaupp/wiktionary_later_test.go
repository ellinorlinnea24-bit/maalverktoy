package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// refusingWiktionary svarar 429 so lenge refuse er sann.
type refusingWiktionary struct {
	sync.Mutex
	refuse bool
	asked  []string
}

func (f *refusingWiktionary) RoundTrip(
	r *http.Request) (*http.Response, error) {
	f.Lock()
	defer f.Unlock()
	q := r.URL.Query()
	what, body, status := "", "", http.StatusOK
	switch word := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]; {
	case q.Get("action") == "query":
		what = "titles " + q.Get("titles")
		body = `{"query":{"pages":[{"title":"gvelv"},` +
			`{"title":"gvankesnik","missing":true},` +
			`{"title":"gvankesnig","missing":true}]}}`
	case q.Get("action") == "parse":
		what, body = "page "+q.Get("page"), `{"parse":{}}`
	default:
		what = "word " + word
		body = `{"nn":[{"language":"Norwegian Nynorsk",` +
			`"partOfSpeech":"Noun",` +
			`"definitions":[{"definition":"vault"}]}]}`
	}
	if f.refuse {
		status, body = http.StatusTooManyRequests, ""
	}
	f.asked = append(f.asked, what)
	return &http.Response{StatusCode: status, Request: r,
		Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (f *refusingWiktionary) set(refuse bool) (asked []string) {
	f.Lock()
	defer f.Unlock()
	asked, f.asked, f.refuse = f.asked, nil, refuse
	return asked
}

func withRefusingWiktionary(t *testing.T) (*refusingWiktionary, *laterQueue) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	eigiVakt(t, time.Minute, time.Minute)
	f := &refusingWiktionary{refuse: true}
	klient, queue := wiktionaryKlient, later
	// Utan «quiet», so prøva ikkje lyt venta eit halvt minutt.
	wiktionaryKlient = &http.Client{Transport: markOnly{f}}
	later = &laterQueue{pause: 5 * time.Millisecond}
	t.Cleanup(func() {
		q := later
		f.set(false)
		ventPaa(t, "køen er tom", func() bool {
			q.Lock()
			defer q.Unlock()
			return !q.running
		})
		wiktionaryKlient, later = klient, queue
	})
	return f, later
}

type markOnly struct{ http.RoundTripper }

func (m markOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := m.RoundTripper.RoundTrip(r)
	if n := merketI(r.Context()); n != nil && err == nil &&
		res.StatusCode == http.StatusTooManyRequests {
		n.skort.Store(true)
	}
	return res, err
}

// Eit ord som fekk 429, ligg paa disken neste gong, og orda som ikkje
// finst, kostar eitt spursmaal i hop.
func TestRefusedWordsAreFetchedLater(t *testing.T) {
	f, q := withRefusingWiktionary(t)
	k := kjelde{namn: "wiktionary", nett: true, sok: sokWiktionary}
	words := []string{"gvelv", "gvankesnik", "gvankesnig"}
	for _, w := range words {
		if _, err := k.spyr(context.Background(), w); !erSein(err) {
			t.Fatalf("%s: %v, venta sein", w, err)
		}
	}
	f.set(false)
	ventPaa(t, "køen er tom", func() bool {
		q.Lock()
		defer q.Unlock()
		return !q.running
	})
	asked := f.set(true)
	want := []string{"titles gvelv|gvankesnik|gvankesnig",
		"word gvelv", "page gvelv"}
	if !slices.Equal(asked, want) {
		t.Errorf("spurde um %q, venta %q", asked, want)
	}
	for i, w := range words {
		s, err := k.spyr(context.Background(), w)
		if err != nil || s.Sein || (len(s.Bolkar) > 0) != (i == 0) {
			t.Errorf("%s: %+v %v", w, s, err)
		}
	}
	if asked := f.set(true); len(asked) > 0 {
		t.Errorf("spurde att um %q", asked)
	}
}

// Kviler Wiktionary, vert han ikkje spurd, men ordet stend i køen.
func TestRestingWiktionaryKeepsTheWord(t *testing.T) {
	f, q := withRefusingWiktionary(t)
	vakt.legg("wiktionary")
	k := kjelde{namn: "wiktionary", nett: true, sok: sokWiktionary}
	if _, err := k.spyr(context.Background(), "gvelv"); !erSein(err) {
		t.Fatal(err)
	}
	f.set(false)
	ventPaa(t, "køen er tom", func() bool {
		q.Lock()
		defer q.Unlock()
		return !q.running
	})
	if asked := f.set(true); !slices.Contains(asked, "page gvelv") {
		t.Errorf("spurde berre um %q", asked)
	}
}

// Svarar han aldri, gjev køen upp.
func TestLaterGivesUp(t *testing.T) {
	f, q := withRefusingWiktionary(t)
	q.pause = time.Microsecond
	q.add(context.Background(), laterWord{word: "gvelv"})
	ventPaa(t, "køen gav upp", func() bool {
		q.Lock()
		defer q.Unlock()
		return !q.running && len(q.waiting) == 0
	})
	if n := len(f.set(true)); n != mostRefused {
		t.Errorf("%d spursmaal, venta %d", n, mostRefused)
	}
}

// Eit ord nokon trykte paa, stend fyre dei telefonen spurde um paa
// fyrehand, men etter dei andre trykte.
func TestTouchedWordsComeFirst(t *testing.T) {
	q := &laterQueue{running: true}
	touch := context.Background()
	ahead := withPrefetch(touch, true)
	add := func(ctx context.Context, words ...string) {
		for _, w := range words {
			q.add(ctx, laterWord{word: w})
		}
	}
	want := func(words ...string) {
		t.Helper()
		var got []string
		for _, w := range q.waiting {
			got = append(got, w.word)
		}
		if !slices.Equal(got, words) {
			t.Errorf("%q, venta %q", got, words)
		}
	}
	add(ahead, "a", "b", "c")
	add(touch, "x", "y")
	want("x", "y", "a", "b", "c")
	add(touch, "b") // trykt paa medan det venta
	add(ahead, "x") // og ikkje attende
	want("x", "y", "b", "a", "c")
	if n := q.tapped(); n != 3 {
		t.Errorf("%d trykte", n)
	}
	for i := len(q.waiting); i < mostLater; i++ {
		add(ahead, fmt.Sprint(i))
	}
	add(ahead, "seint") // køen er full
	add(touch, "z")
	if n := len(q.waiting); n != mostLater || q.waiting[3].word != "z" ||
		q.waiting[n-1].word != fmt.Sprint(mostLater-2) {
		t.Errorf("full kø: %d %+v … %+v", n, q.waiting[:5],
			q.waiting[n-1])
	}
}

// Merket kjem med spursmaalet, og eit trykt ord vert henta fyrst, utan at
// dei hine vert sorterte fyrst.
func TestTouchedWordIsFetchedFirst(t *testing.T) {
	f, q := withRefusingWiktionary(t)
	q.pause = 100 * time.Millisecond
	h := markPrefetch(wiktionaryRoute(time.Second))
	ask := func(word, prefetch string) {
		r := httptest.NewRequest("GET", "/wiktionary?word="+word, nil)
		r.Header.Set(prefetchHeader, prefetch)
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	ask("gvankesnik", "1")
	ask("gvankesnig", "1")
	ask("gvelv", "")
	f.set(false)
	ventPaa(t, "køen er tom", func() bool {
		q.Lock()
		defer q.Unlock()
		return !q.running
	})
	want := []string{"word gvelv", "page gvelv",
		"titles gvankesnik|gvankesnig"}
	if got := f.set(true); !slices.Equal(got, want) {
		t.Errorf("spurde um %q, venta %q", got, want)
	}
}

// Vert Wiktionary trøytt att, er eit ord paa fyrehand framleis det.
func TestRefusedPrefetchStaysBehind(t *testing.T) {
	_, q := withRefusingWiktionary(t)
	q.add(withPrefetch(context.Background(), true),
		laterWord{word: "gvelv"})
	time.Sleep(50 * time.Millisecond)
	q.Lock()
	defer q.Unlock()
	if len(q.waiting) != 1 || q.tapped() != 0 {
		t.Errorf("%+v", q.waiting)
	}
}

// «Per» og «per» hev same filnamnet, so «Per» vert ikkje spurd um i hop.
func TestUnknownLeavesOutNames(t *testing.T) {
	q := &laterQueue{waiting: []laterWord{{word: "Per"}, {word: "per"},
		{word: "a|b"}, {word: "gvelv", page: true}, {word: "hus"}},
		exists: map[string]bool{"hus": true}}
	if got := q.unknown(); !slices.Equal(got, []string{"per"}) {
		t.Errorf("%q", got)
	}
}
