package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// slowWiktionary er ei ordbok der Wiktionary svarar fyrst naar let er
// stengd. «gvelv» stend i Aasen òg; «gvank» berre hjaa Wiktionary.
func slowWiktionary(t *testing.T) (b *Bibliotek, let chan struct{},
	asked *atomic.Int32) {
	let, asked = make(chan struct{}), new(atomic.Int32)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path != "/tyding" {
			http.NotFound(w, r)
			return
		}
		asked.Add(1)
		q := r.URL.Query()
		var k []string
		if q.Get("ord") == "gvelv" {
			k = append(k, `{"kjelde":"aasen","linor":["eit kvelv"]}`)
		}
		if strings.Contains(q.Get("kjelder"), "wiktionary") {
			<-let
			k = append(k, `{"kjelde":"wiktionary","linor":["a vault"]}`)
		}
		io.WriteString(w, `{"kjelder":[`+strings.Join(k, ",")+`]}`)
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}, let, asked
}

// Lappen kjem utan Wiktionary, og heile svaret kjem etterpaa. Det vert det
// same som um ein hadde venta.
func TestCardDoesNotWait(t *testing.T) {
	b, let, asked := slowWiktionary(t)
	ctx := context.Background()
	var all sync.WaitGroup
	for range 5 { // lappen, upphavet og fingeren spyr samstundes
		all.Add(1)
		go func() {
			defer all.Done()
			s := b.lookUpNow(ctx, "gvelv", "", "nn", 1)
			if len(s.Kjelder) != 1 || !s.Late || s.Pending != 2 {
				t.Errorf("%+v", s)
			}
		}()
	}
	all.Wait()
	if n := asked.Load(); n > 2 {
		t.Errorf("fem spurde i lag, og ordboki fekk %d spursmaal", n)
	}
	close(let)
	s := b.lookUpNow(ctx, "gvelv", "", "nn", 2)
	if len(s.Kjelder) != 2 || s.Late || s.Pending != 0 {
		t.Errorf("heile svaret: %+v", s)
	}
}

// Kjenner ingen annan ordet, ventar me paa Wiktionary, og gissar ikkje.
func TestCardWaitsForTheOnlyAnswer(t *testing.T) {
	b, let, _ := slowWiktionary(t)
	close(let)
	s := b.lookUpNow(context.Background(), "gvank", "", "nn", 0)
	if len(s.Kjelder) != 1 || s.Late || s.Pending != 0 || s.Form != "" {
		t.Errorf("%+v", s)
	}
}

// Fyrst det som ligg paa disken, so NAOB, og det fyrste svaret vert
// ikkje hugsa. I ei dansk bok stend den danske tydingi heile tidi.
func TestCardInStages(t *testing.T) {
	naob := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		entry := func(source, gloss string) string {
			return `{"kjelde":"` + source + `","uppslag":[{"lemma":` +
				`"gvelv","klassa":"namnord","tydingar":["` +
				gloss + `"]}]}`
		}
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"gvelv",`+
				`"class":"namnord","norwegian":["gvelv"]}]}`)
		case "/tyding":
			var k []string
			has := func(s string) bool {
				return strings.Contains(q.Get("kjelder"), s)
			}
			if has("dansk") {
				k = append(k, entry("dansk", "paa dansk"))
			}
			if has("naob") {
				<-naob
				k = append(k, entry("naob", "paa norsk"))
			}
			io.WriteString(w, `{"kjelder":[`+
				strings.Join(k, ",")+`]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	ctx := context.Background()
	a := b.lookUpNow(ctx, "gvelv", "", "ibsen", 0)
	if p := a.Plator()[0]; p.Tyding != "paa dansk" || a.Pending != 1 {
		t.Errorf("fyrst: %+v, Pending %d", p, a.Pending)
	}
	if _, ok := b.minne.hent("ibsen|gvelv"); ok {
		t.Error("det fyrste svaret vart hugsa")
	}
	close(naob)
	for _, pending := range []int{2, 0} { // so upphavet og Wiktionary
		a = b.lookUpNow(ctx, "gvelv", "", "ibsen", a.Pending)
		if p := a.Plator()[0]; p.Tyding != "paa dansk" ||
			len(a.Kjelder) != 2 || a.Kjelder[1].Kjelde != "naob" ||
			a.Pending != pending || a.Late != (pending > 0) {
			t.Errorf("so: %+v, Pending %d", p, a.Pending)
		}
	}
}

func TestLiftEdition(t *testing.T) {
	told := []Ordkjelda{{Kjelde: "aasen", Uppslag: []Uppslag{
		{Lemma: "gvelv", Tydingar: []string{"tak"}}}}}
	for _, d := range []struct {
		key  string
		utg  int
		k    []Ordkjelda
		want int
	}{
		{"nn|gvelv", 5, nil, ordutgaave},
		{"ibsen|gvelv", 5, told, 5},
		{"ibsen|gvelv", 6, nil, ordutgaave},
		{"aasen|gvelv", 6, told, ordutgaave},
		{"aasen|gvank", 6, nil, 6},
		{"nn|gvelv", 4, told, 4},
	} {
		if n := liftEdition(d.key, Ordside{Utg: d.utg,
			Kjelder: d.k}); n != d.want {
			t.Errorf("%s %d: %d", d.key, d.utg, n)
		}
	}
}
