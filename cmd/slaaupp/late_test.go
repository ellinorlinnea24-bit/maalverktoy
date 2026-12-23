package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// svararMed er ein tenar som alltid gjev same statusen.
func svararMed(t *testing.T, status int) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		_ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// spyrStatus hentar adr og gjev statusen som feil naar han ikkje er 200.
func spyrStatus(ctx context.Context, k *http.Client, adr string) error {
	r, err := http.NewRequestWithContext(ctx, "GET", adr, nil)
	if err != nil {
		return err
	}
	res, err := k.Do(r)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

// 429 og 5xx gjeng yver, og ordet skal verta spurt um att. 403 og 404 er
// svar: dei vert ikkje annleis av at ein spyr.
func TestMellombelsFeilErSein(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	klient := nettklient()
	prøv := func(status int, gøymer, vil bool) {
		adr := svararMed(t, status)
		svar := spyrAlle(context.Background(), []kjelde{{namn: "x",
			nett: true, sok: func(ctx context.Context,
				_ string) (Svar, error) {
				err := spyrStatus(ctx, klient, adr)
				if gøymer {
					err = nil
				}
				return Svar{}, err
			}}}, "gvelv")[0]
		if svar.Sein != vil {
			t.Errorf("%d (gøymer %v): %+v", status, gøymer, svar)
		}
		feil := !gøymer && status != http.StatusOK
		if feil != strings.Contains(svar.Feil, strconv.Itoa(status)) {
			t.Errorf("%d: feilen er %q", status, svar.Feil)
		}
		if kviler, _ := vakt.kviler("x"); kviler {
			t.Errorf("%d: ho svara, og skal ikkje kvila", status)
		}
	}
	yver := []int{429, 500, 502, 503}
	for _, status := range append([]int{200, 400, 403, 404}, yver...) {
		vil := slices.Contains(yver, status)
		prøv(status, false, vil)
		// Wikiquote let som inkje naar han fær 429.
		prøv(status, true, vil)
	}
}

// Ei grunnform som fær 503 i andre umgangen, gjer òg svaret ufullstendig.
func TestMellombelsFeilIAndreUmgangen(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	adr, klient := svararMed(t, 503), nettklient()
	valde := []kjelde{
		{namn: "ordbank", sok: func(context.Context, string) (Svar,
			error) {
			return Svar{Grunnformer: []string{"gvelv"}}, nil
		}},
		{namn: "x", nett: true, sok: func(ctx context.Context,
			ord string) (Svar, error) {
			if ord == "gvelv" {
				spyrStatus(ctx, klient, adr)
			}
			return Svar{}, nil
		}},
	}
	svar := spyrAlle(context.Background(), valde, "gvelvi")
	if len(seine(svar)) != 0 {
		t.Fatalf("for tidleg: %v", seine(svar))
	}
	andreUmgangen(context.Background(), valde, svar, "gvelvi", nil)
	if s := seine(svar); !slices.Equal(s, []string{"x"}) {
		t.Errorf("seine: %v", s)
	}
}
