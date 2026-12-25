package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// samband er kor lenge me freistar aa faa samband med ei kjelda. Grensa
// er stuttare enn nettfrist, so me veit at tenaren er burte fyrr
// uppslaget sluttar aa venta.
const samband = 2500 * time.Millisecond

type koplar func(ctx context.Context, nett, adr string) (net.Conn, error)

// nettklient er klienten til éi kjelda. Kvar kjelda hev sin eigen, so dei
// ikkje deler samband eller grensor.
func nettklient() *http.Client {
	return klientMed((&net.Dialer{Timeout: samband,
		KeepAlive: 30 * time.Second}).DialContext)
}

func klientMed(kopla koplar) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = kopla
	t.TLSHandshakeTimeout = samband
	return &http.Client{Transport: &sambandsvakt{RoundTripper: t}}
}

// nettmerke er det klienten melder til spyrNett. Kjeldone set gjerne feilen
// um til tekst, eller gøymer honom, so han kann ikkje lesast or svaret.
type nettmerke struct {
	burte atomic.Bool // tenaren svara ikkje i det heile
	skort atomic.Bool // 429 eller 5xx: ein annan gong gjeng det
}

type merkenykel struct{}

// merketI er nil naar hentingi ikkje gjeng gjenom spyrNett.
func merketI(ctx context.Context) *nettmerke {
	m, _ := ctx.Value(merkenykel{}).(*nettmerke)
	return m
}

// mellombels segjer um svaret vantar noko for ein feil som gjeng yver.
func (m *nettmerke) mellombels() bool {
	return m != nil && (m.burte.Load() || m.skort.Load())
}

// sambandsvakt melder til spyrNett naar tenaren ikkje svarar i det heile,
// eller segjer at han ikkje kann svara no.
//
// Eit samband som ryk med ein gong, held ingen att, og vert ikkje meldt:
// ei maskin som nett hev vakna, skal ikkje missa alle ordbøkene.
//
// Han held òg fred so lenge ein tenar hev bede um det. Wiktionary svarar
// 429 og «Retry-After: 36» etter eit titals ord paa rad, og spyr me i eitt
// kjøyr likevel, slepp han oss aldri til att.
type sambandsvakt struct {
	http.RoundTripper
	quiet sync.Map // vert -> time.Time: ingen spurnad fyrr
}

var errQuiet = errors.New("kjelda hev bede oss um aa venta")

// Kor lenge me tegjer naar tenaren ikkje segjer det, og det lengste me
// tek han paa ordet.
const (
	usualQuiet = 30 * time.Second
	mostQuiet  = 15 * time.Minute
)

// retryAfter les hovudet: sekund, eller eit klokkeslett.
func retryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	d := usualQuiet
	if n, err := strconv.Atoi(v); err == nil {
		d = time.Duration(n) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = time.Until(t)
	}
	switch {
	case d < time.Second:
		return time.Second
	case d > mostQuiet:
		return mostQuiet
	}
	return d
}

func (s *sambandsvakt) RoundTrip(r *http.Request) (*http.Response, error) {
	m := merketI(r.Context())
	until, ok := s.quiet.Load(r.URL.Host)
	if ok && time.Now().Before(until.(time.Time)) {
		if m != nil {
			m.skort.Store(true)
		}
		return nil, errQuiet
	}
	svar, err := s.RoundTripper.RoundTrip(r)
	if err == nil && svar.StatusCode == http.StatusTooManyRequests {
		s.quiet.Store(r.URL.Host,
			time.Now().Add(retryAfter(svar.Header)))
	}
	if m == nil {
		return svar, err
	}
	var nett net.Error
	switch {
	case errors.As(err, &nett) && nett.Timeout():
		m.burte.Store(true)
	case err == nil && (svar.StatusCode == http.StatusTooManyRequests ||
		svar.StatusCode >= 500):
		m.skort.Store(true)
	}
	return svar, err
}
