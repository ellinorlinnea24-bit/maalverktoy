package main

import (
	"context"
	"errors"
	"net"
	"net/http"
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
	return &http.Client{Transport: sambandsvakt{t}}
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
type sambandsvakt struct{ http.RoundTripper }

func (s sambandsvakt) RoundTrip(r *http.Request) (*http.Response, error) {
	svar, err := s.RoundTripper.RoundTrip(r)
	m := merketI(r.Context())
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
