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

// utanSamband er merket spyrNett legg i ctx. Kjeldone set gjerne feilen
// um til tekst, so han kann ikkje lesast or svaret deira.
type utanSamband struct{}

// sambandsvakt melder til spyrNett naar tenaren ikkje svarar i det heile.
// Eit samband som ryk med ein gong, held ingen att, og vert ikkje meldt:
// ei maskin som nett hev vakna, skal ikkje missa alle ordbøkene.
type sambandsvakt struct{ http.RoundTripper }

func (s sambandsvakt) RoundTrip(r *http.Request) (*http.Response, error) {
	svar, err := s.RoundTripper.RoundTrip(r)
	var nett net.Error
	if errors.As(err, &nett) && nett.Timeout() {
		m, ok := r.Context().Value(utanSamband{}).(*atomic.Bool)
		if ok {
			m.Store(true)
		}
	}
	return svar, err
}
