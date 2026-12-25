package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ordi og artiklane er uppdikta; oppsettet er det ws.dsl.dk hev.
const gvelvDDO = `<html><body><span class="ar" id="11">
 <span class="head"><span class="k">gvelv</span></span>
 <span class="pos">substantiv</span>
 <span class="def"><span class="etym">fra <span class="k">gvo</span></span>
  <span class="def"><span class="l">1</span>
   <span class="dtrn">buet snurr der hviler på fire
     stolper • ofte af sten</span>
   <span class="ex">et gvelv af sten</span><span class="ex">to gvelv</span>
   <span class="def"><span class="l">1.a</span>
    <span class="dtrn">det mørke rum under en sådan snurr –
     <span class="co"><span class="style">overført</span> </span></span>
   </span>
  </span>
  <span class="def"><span class="l">2</span>
   <span class="onyms synonyms"><span class="synonym">
    <span class="k"><a href="query?id=9">snurr</a></span></span></span>
  </span>
  <span class="idiom"><span class="idiom" id="5">
   <span class="k">gå i gvelv</span><span class="def"><span class="def">
    <span class="l"> </span><span class="dtrn">forsvinde</span></span></span>
  </span></span>
 </span></span></body></html>`

const gvelvODS = `<html><body><div class="article" id="21">
 <span class="match">Gvelv,</span> <i>et.</i> <b>(</b><i>af</i> gvo<b>)</b>
 <span class="semdel"><span class="semem">
 <b class="hovedbetydning">1)</b> <i><span class="spatieret">buet
 snurr</span> (af sten ell. tømmer), der hviler paa fire stolper olgn.
 (jf.</i> <a href="?id=3">Snurr 1</a><i>). (han)</i> stod under Gvelvet.
 <i>Gvo.S.12.</i>
 <span class="dividerDouble"> </span> <i>i forkortede udtr. som:</i> *Gvelv og
 Bue. <i>Gvo.S.13.</i>
 <span class="dividerDouble"> </span> <i>i egl. bet.</i> et Gvelv.
 <span class="subsem"><b class="underbetydning">1.<span
 class="lille">1</span>)</b> <i>(bot.) navn paa en urt, Gvelvus. Gvo.14.</i>
 Den blomstrer.</span></span></span>
 <span class="semdel"><span class="semem">
 <b class="hovedbetydning">2)</b> <i>i forb. m.</i> et <i>(ell.</i> to<i>):
 ikke en eneste. GvoL.</i> der var ei et Gvelv.</span></span>
 <span class="plusdel"><span class="semem"><i>eit tillegg.</i></span></span>
 </div></body></html>`

const noArticle = `<div class="nomatch"><h2>Ingen ord</h2></div>`

func TestParseDDO(t *testing.T) {
	got := parseDDO([]byte(gvelvDDO))
	want := []sense{
		{"1", "buet snurr der hviler på fire stolper • ofte af sten",
			[]string{"et gvelv af sten", "to gvelv"}},
		{"1.a", "det mørke rum under en sådan snurr – overført", nil},
		{"2", "snurr", nil},
	}
	if !slices.EqualFunc(got, want, sameSense) {
		t.Errorf("%+v", got)
	}
	// Er det berre faste uttrykk, segjer dei kva dei er.
	i := strings.Index(gvelvDDO, `<span class="def"><span class="l">1<`)
	j := strings.Index(gvelvDDO, `<span class="idiom">`)
	got = parseDDO([]byte(gvelvDDO[:i] + gvelvDDO[j:]))
	if len(got) != 1 || got[0].text != "gå i gvelv: forsvinde" {
		t.Errorf("%+v", got)
	}
	if got := parseDDO([]byte(noArticle)); got != nil {
		t.Error(got)
	}
}

func sameSense(a, b sense) bool {
	return a.nr == b.nr && a.text == b.text &&
		slices.Equal(a.examples, b.examples)
}

// Sitati og kjeldone er ikkje med, og ingen inngang til eit sitat.
func TestParseODS(t *testing.T) {
	got := parseODS([]byte(gvelvODS))
	want := []sense{
		{"1", "buet snurr (af sten ell. tømmer), der hviler paa fire " +
			"stolper olgn.", nil},
		{"1.1", "(bot.) navn paa en urt, Gvelvus.", nil},
		{"2", "i forb. m. et (ell. to): ikke en eneste.", nil},
	}
	if !slices.EqualFunc(got, want, sameSense) {
		t.Errorf("%+v", got)
	}
	// Ein lang artikkel gjev dei nummererte.
	long := strings.Replace(gvelvODS, `<b class="underb`, strings.Repeat(
		`<span class="dividerDouble"> </span> <i>om ein snurr.</i> S.`,
		mostODS)+`<b class="underb`, 1)
	if got := parseODS([]byte(long)); len(got) != 3 {
		t.Errorf("%d tydingar", len(got))
	}
}

type articleServer struct {
	sync.Mutex
	pages map[string]string
	asked []string
	agent string
	code  int
}

func (s *articleServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	a := strings.Split(r.URL.Path, "/")[1] + "/" + r.URL.Query().Get("id")
	s.asked, s.agent = append(s.asked, a), r.Header.Get("User-Agent")
	page, ok := s.pages[a]
	if !ok {
		page = noArticle
	}
	if s.code != 0 {
		w.WriteHeader(s.code)
		page = "<script>challenge()</script>"
	}
	io.WriteString(w, page)
}

func (s *articleServer) take() []string {
	s.Lock()
	defer s.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}

func articleFixture(t *testing.T) *articleServer {
	eigenBuffer(t)
	folder, err := bufferMappa()
	if err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		ddoBuffer: "gvelv\tgvelv\t\tsb.\t11\ngvelver\tgvelv\t\tsb.\t11\n" +
			"gvåse\tgvåse\t\tvb.\t12\n",
		odsBuffer:      "Gvelv\t\tsb.\t21\ngvaase\t\tv.\t22\n",
		flexikonBuffer: "\n",
		"dannet-words.csv": "word-11,gvelv,Noun,x\n" +
			"word-12,gvåse,Verb,x\n",
		"dannet-senses.csv": "s1,y1,word-11\ns2,y2,word-12\n" +
			"s3,y3,word-12\n",
		"dannet-synsets.csv": "y1,buet snurr der hviler på…,x\n" +
			"y2,snurre rundt om en…,x\ny3,snurre langsomt,x\n",
		"dannet-examples.csv": "s1,et gvelv\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, file),
			[]byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &articleServer{pages: map[string]string{
		"ddo/11": gvelvDDO, "ods/21": gvelvODS}}
	server := httptest.NewServer(s)
	url, client, p, q, v := articleURL, articleClient, articlePace,
		laterArticles, vakt
	articleURL, articleClient = server.URL+"/", nettklient()
	articlePace = &pace{gap: time.Millisecond, burst: 4}
	vakt = &nettvakt{hent: hentefrist, kvil: kviletid}
	laterArticles = &laterQueue{pause: time.Hour, rest: time.Hour,
		wake: q.wake, get: q.get}
	t.Cleanup(func() {
		server.Close()
		articleURL, articleClient, articlePace, laterArticles, vakt =
			url, client, p, q, v
	})
	return s
}

func meaningsIn(s Svar) (ut []string) {
	for _, u := range s.Uppslag {
		for _, m := range u.Tydingar {
			ut = append(ut, u.Kjelde+": "+m.Tekst)
		}
	}
	return ut
}

// Dei heile tydingane kjem, fyrst DDO og so ODS, og vert henta éin gong.
func TestWholeDanishMeanings(t *testing.T) {
	server := articleFixture(t)
	for range 2 {
		s, err := sokDansk(context.Background(), "gvelver")
		if err != nil || s.Sein {
			t.Fatal(err, s.Sein)
		}
		got := meaningsIn(s)
		if len(got) != 6 || got[0] != nameDDO+": buet snurr der "+
			"hviler på fire stolper • ofte af sten" ||
			!strings.HasPrefix(got[3], nameODS+": buet snurr (af") {
			t.Errorf("%q", got)
		}
		if e := s.Uppslag[0].Tydingar[0].Doeme; len(e) != 2 {
			t.Error(e)
		}
	}
	if asked := server.take(); !slices.Equal(asked,
		[]string{"ddo/11", "ods/21"}) {
		t.Error(asked)
	}
	if !strings.Contains(server.agent, "Safari/") ||
		strings.Contains(server.agent, "slaaupp") {
		t.Error(server.agent)
	}
}

// Hev ingi av bøkene artikkelen, er det heile hjaa DanNet med, og aldri
// det avkorta. Det er svaret, so ingen spyr att.
func TestNoArticleNoCutMeaning(t *testing.T) {
	server := articleFixture(t)
	for range 2 {
		s, err := sokDansk(context.Background(), "gvåse")
		if err != nil || s.Sein {
			t.Fatal(err, s.Sein)
		}
		for _, b := range s.Bolkar {
			if strings.Contains(strings.Join(b.Linor, "\n"), "…") {
				t.Error(b.Linor)
			}
		}
		if !slices.ContainsFunc(s.Bolkar, func(b Bolk) bool {
			return slices.Contains(b.Linor, "snurre langsomt")
		}) {
			t.Error("den heile tydingi vantar")
		}
	}
	if asked := server.take(); !slices.Equal(asked,
		[]string{"ddo/12", "ods/22"}) {
		t.Error(asked)
	}
}

func TestWhoMayFetch(t *testing.T) {
	server := articleFixture(t)
	// Ei norsk bok som er med: ingen ting vert henta eller sett i kø.
	s, _ := sokDansk(cachedOnly(context.Background()), "gvelv")
	if len(meaningsIn(s)) > 0 || s.Sein || slices.ContainsFunc(s.Bolkar,
		func(b Bolk) bool {
			return strings.HasPrefix(b.Yverskrift, "DanNet")
		}) ||
		len(laterArticles.waiting) > 0 {
		t.Error(meaningsIn(s), s.Sein, laterArticles.waiting)
	}
	// Paa fyrehand stend dei i køen.
	s, _ = sokDansk(withPrefetch(context.Background(), true), "gvelv")
	if !s.Sein || len(laterArticles.waiting) != 2 {
		t.Error(s.Sein, laterArticles.waiting)
	}
	if asked := server.take(); asked != nil {
		t.Error(asked)
	}
	if err := laterArticles.fetch(context.Background(),
		laterArticles.waiting[0]); err != nil {
		t.Error(err)
	}
	if asked := server.take(); !slices.Equal(asked, []string{"ddo/11"}) {
		t.Error(asked)
	}
}

// Ordi i ei dansk bok som er med, vert ikkje henta med ein gong. Dei stend
// attum alle andre, i den rekkja dei kom, og flyt fram ved eit trykk.
func TestWholeBookComesLast(t *testing.T) {
	server := articleFixture(t)
	ask := func(query string) context.Context {
		q, _ := url.ParseQuery(query)
		return articlesParam(context.Background(), q)
	}
	if s, _ := sokDansk(ask("articles=later"), "gvåse"); !s.Sein {
		t.Error("svaret segjer ikkje at det vantar noko")
	}
	touch := context.Background()
	laterArticles.add(withPrefetch(touch, true),
		laterWord{word: "ddo/1", page: true})
	laterArticles.add(touch, laterWord{word: "ddo/2", page: true})
	order := func(want ...string) {
		t.Helper()
		var got []string
		for _, w := range laterArticles.waiting {
			got = append(got, w.word)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q, venta %q", got, want)
		}
	}
	order("ddo/2", "ddo/1", "ddo/12", "ods/22")
	sokDansk(ask("articles=later"), "gvåse") // ikkje tvo gonger
	laterArticles.add(touch, laterWord{word: "ods/22", page: true})
	order("ddo/2", "ods/22", "ddo/1", "ddo/12")
	if asked := server.take(); asked != nil {
		t.Error(asked)
	}
	if err := (article{bookDDO, "12"}).fetch(touch); err != nil {
		t.Fatal(err)
	}
	sokDansk(ask("articles=later"), "gvåse")
	server.take()
	(article{bookDDO, "12"}).fetch(touch)
	if asked := server.take(); asked != nil {
		t.Error("henta att:", asked)
	}
}

// Køen toler at slaaupp vert sett i gang att. Det som alt er henta, stend
// ikkje der lenger, um fili er eldre.
func TestBookQueueSurvivesRestart(t *testing.T) {
	articleFixture(t)
	file := filepath.Join(t.TempDir(), "later.json")
	have := func(w laterWord) bool { return w.word == "ddo/1" }
	q := &laterQueue{pause: time.Hour}
	q.open(file)
	for _, w := range []string{"ddo/1", "ddo/2", "ods/3"} {
		q.add(context.Background(), laterWord{word: w, page: true,
			book: true})
	}
	q.Lock()
	if q.saving == nil {
		t.Error("køen vert aldri skriven")
	}
	q.save()
	q.Unlock()
	after := &laterQueue{pause: time.Hour, have: have}
	after.open(file)
	want := []laterWord{{"ddo/2", true, true, true},
		{"ods/3", true, true, true}}
	if !slices.Equal(after.waiting, want) || !after.running {
		t.Errorf("%+v", after.waiting)
	}
}

// Ei lang bok tek ikkje plassen fraa eit trykk, og eit ord slaaupp ikkje
// fær, gjeng bak dei andre i boki.
func TestLongBookLeavesRoom(t *testing.T) {
	q := &laterQueue{running: true, rest: time.Millisecond}
	for i := range 3 * mostLater {
		q.add(context.Background(), laterWord{word: fmt.Sprint(i),
			book: true})
	}
	if n := len(q.waiting); n != 3*mostLater {
		t.Error(n)
	}
	q.takeRest()
	if q.waiting[0].word != "1" || q.waiting[3*mostLater-1].word != "0" {
		t.Error(q.waiting[0], q.waiting[3*mostLater-1])
	}
	q.add(context.Background(), laterWord{word: "trykt"})
	q.add(withPrefetch(context.Background(), true),
		laterWord{word: "fyrehand"})
	if q.waiting[0].word != "trykt" || q.waiting[1].word != "fyrehand" {
		t.Error(q.waiting[:3])
	}
	q.takeRest() // berre éin av kvart slag
	if q.waiting[0].word != "trykt" {
		t.Error(q.waiting[:3])
	}
}

// Køen held seg under éin artikkel i sekundet, og tegjer i 15 minutt.
func TestArticleQueuePace(t *testing.T) {
	if articleGap < time.Second || laterArticles.pause < articleGap ||
		laterArticles.tappedPause < articleGap ||
		laterArticles.rest != 15*time.Minute {
		t.Errorf("%+v", laterArticles.pause)
	}
	server := articleFixture(t)
	server.code = http.StatusAccepted // ei botsperra
	q := &laterQueue{pause: time.Microsecond, rest: time.Hour,
		wake: make(chan struct{}, 1), get: laterArticles.get}
	q.add(context.Background(), laterWord{word: "ddo/11", page: true,
		book: true})
	q.add(context.Background(), laterWord{word: "ods/21", page: true,
		book: true})
	time.Sleep(200 * time.Millisecond)
	if asked := server.take(); len(asked) != 1 {
		t.Error("spurde att:", asked)
	}
	q.Lock()
	defer q.Unlock()
	if len(q.waiting) != 2 {
		t.Errorf("%+v", q.waiting)
	}
}

// Ei botsperra er ikkje eit svar. Me tegjer daa, og ordet ventar i køen,
// fyre dei paa fyrehand.
func TestChallengeIsNoAnswer(t *testing.T) {
	server := articleFixture(t)
	server.code = http.StatusAccepted
	sokDansk(withPrefetch(context.Background(), true), "gvåse")
	for range 2 {
		s, err := sokDansk(context.Background(), "gvelv")
		if err != nil || !s.Sein || len(meaningsIn(s)) > 0 {
			t.Fatal(err, s.Sein, meaningsIn(s))
		}
	}
	if asked := server.take(); len(asked) != 1 {
		t.Error("spurde att:", asked)
	}
	if _, ok := (article{bookDDO, "11"}).cached(); ok {
		t.Error("utfordringi ligg paa disken")
	}
	if w := laterArticles.waiting; len(w) != 4 || w[0].word != "ddo/11" ||
		w[1].word != "ods/21" || !w[2].prefetch {
		t.Errorf("%+v", w)
	}
}

func TestPace(t *testing.T) {
	p := &pace{gap: 40 * time.Millisecond, burst: 2}
	start := time.Now()
	for range 4 { // tvo straks, og so tvo pausor
		if err := p.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 75*time.Millisecond {
		t.Error(d)
	}
}

// Ventar me paa vaar eigen tur, er ikkje tenaren burte av den grunn.
func TestPaceIsNotAnOutage(t *testing.T) {
	server := articleFixture(t)
	articlePace = &pace{gap: time.Hour, burst: 1}
	articlePace.wait(context.Background())
	s, _ := sokDansk(context.Background(), "gvelv")
	if !s.Sein || len(laterArticles.waiting) != 2 {
		t.Error(s.Sein, laterArticles.waiting)
	}
	if rests, _ := vakt.kviler("ordnet"); rests {
		t.Error("ordnet kviler")
	}
	articlePace = &pace{gap: time.Millisecond, burst: 1}
	if s, _ = sokDansk(context.Background(), "gvelv"); s.Sein {
		t.Error("framleis sein")
	}
	if asked := server.take(); len(asked) != 2 {
		t.Error(asked)
	}
}

// Eit trykk ventar ikkje ut den lange pausa i køen.
func TestTapShortensThePause(t *testing.T) {
	got := make(chan string, 2)
	q := &laterQueue{pause: time.Hour, tappedPause: time.Millisecond,
		rest: time.Hour, wake: make(chan struct{}, 1),
		get: func(_ context.Context, w laterWord) error {
			got <- w.word
			return nil
		}}
	q.add(withPrefetch(context.Background(), true),
		laterWord{word: "ddo/1", page: true})
	q.add(context.Background(), laterWord{word: "ddo/2", page: true})
	select {
	case w := <-got:
		if w != "ddo/2" {
			t.Error(w)
		}
	case <-time.After(5 * time.Second):
		t.Error("ordet kom ikkje")
	}
}
