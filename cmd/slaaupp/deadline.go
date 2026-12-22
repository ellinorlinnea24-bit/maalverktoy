package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Kvar nettkjelda hev si eigi stutte tidsgrensa, so ei daud kjelda aldri
// held dei hine att.
//
// Fyrr delte alle kjeldone og alle umgangane éi klokka paa tjuge
// sekund. Daa ISLEX slutta aa svara, brukte ho upp heile klokka: kvart
// nytt ord tok tjuge sekund, og umgangane etterpaa fekk ingi tid att.
//
// No gjeng det slik:
//
//   - Uppslaget ventar ei stutt stund (nettfrist) paa kvar kjelda, og
//     syner det som er klart.
//   - Hentingi gjeng vidare i bakgrunnen til hentefrist. Er kjelda berre
//     treg, ligg svaret i bufferen neste gong.
//   - Kjem det ingen ting daa heller, fær kjelda kvila. Ingen ventar paa
//     ei kvilande kjelda. Me spyr henne i bakgrunnen med jamne millomrom,
//     og ho er med att so snart ho svarar.

const (
	nettfrist  = 3 * time.Second
	hentefrist = 10 * time.Second
	kviletid   = time.Minute
)

// seinFeil segjer at kjelda ikkje rakk aa svara, eller at ho kviler. Ho
// kann ha eit svar ein annan gong, so uppslaget er ikkje heilt.
type seinFeil struct{ grunn string }

func (f seinFeil) Error() string { return f.grunn }

func erSein(err error) bool {
	var f seinFeil
	return errors.As(err, &f)
}

// nettvakt veit kva kjeldor som kviler.
type nettvakt struct {
	hent, kvil time.Duration

	laas sync.Mutex
	// neste er naar ei kvilande kjelda skal verta spurd att.
	neste map[string]time.Time
}

var vakt = &nettvakt{hent: hentefrist, kvil: kviletid}

// kviler segjer um kjelda kviler, og um tidi er komi til aa prøva henne.
func (v *nettvakt) kviler(namn string) (kviler, prøv bool) {
	v.laas.Lock()
	defer v.laas.Unlock()
	naar, kviler := v.neste[namn]
	if !kviler || time.Now().Before(naar) {
		return kviler, false
	}
	v.neste[namn] = time.Now().Add(v.kvil) // éin prøver um gongen
	return true, true
}

func (v *nettvakt) legg(namn string) {
	v.laas.Lock()
	defer v.laas.Unlock()
	if v.neste == nil {
		v.neste = map[string]time.Time{}
	}
	v.neste[namn] = time.Now().Add(v.kvil)
}

func (v *nettvakt) vekk(namn string) {
	v.laas.Lock()
	defer v.laas.Unlock()
	delete(v.neste, namn)
}

// spyrNett ventar høgst frist paa hent. Ho kjem attende daa, ogso um hent
// ikkje bryr seg um ctx.
func spyrNett[T any](ctx context.Context, v *nettvakt, namn string,
	frist time.Duration,
	hent func(context.Context) (T, error)) (T, error) {
	var tom T
	if ctx.Err() != nil {
		return tom, seinFeil{"det vart ikkje tid til å spyrja"}
	}
	kviler, prøv := v.kviler(namn)
	if kviler && !prøv {
		return tom, seinFeil{"kviler — ho svara ikkje sist"}
	}

	// Hentingi lever lenger enn uppslaget.
	heile := v.hent
	if frist > heile {
		heile = frist
	}
	inne, stogg := context.WithTimeout(context.WithoutCancel(ctx), heile)
	context.AfterFunc(inne, func() {
		if errors.Is(inne.Err(), context.DeadlineExceeded) {
			v.legg(namn)
		}
	})
	type utfall struct {
		svar T
		feil error
	}
	ut := make(chan utfall, 1)
	go func() {
		defer stogg()
		svar, feil := hent(inne)
		if feil == nil && inne.Err() == nil {
			v.vekk(namn)
		}
		ut <- utfall{svar, feil}
	}()
	if prøv {
		return tom, seinFeil{"kviler — me prøver henne no"}
	}

	klokka := time.NewTimer(frist)
	defer klokka.Stop()
	select {
	case u := <-ut:
		return u.svar, u.feil
	case <-klokka.C:
	case <-ctx.Done():
		// Lesaren gjekk sin veg: daa treng ingen svaret.
		if errors.Is(ctx.Err(), context.Canceled) {
			stogg()
			return tom, ctx.Err()
		}
	}
	return tom, seinFeil{fmt.Sprintf("svara ikkje innan %g s",
		frist.Seconds())}
}

// spyr er den einaste vegen til sok. Dei lokale kjeldone hev ingi eigi
// grensa: fyrste gongen kann dei trenga tid til aa byggja registeret.
func (k kjelde) spyr(ctx context.Context, ord string) (Svar, error) {
	if !k.nett {
		return k.sok(ctx, ord)
	}
	frist := k.frist
	if frist == 0 {
		frist = nettfrist
	}
	return spyrNett(ctx, vakt, k.namn, frist,
		func(ctx context.Context) (Svar, error) {
			return k.sok(ctx, ord)
		})
}

// seine gjev namni paa kjeldone som ikkje rakk aa svara.
func seine(svar []Svar) []string {
	var ut []string
	for _, s := range svar {
		if s.Sein {
			ut = append(ut, s.Kjelde)
		}
	}
	return ut
}
