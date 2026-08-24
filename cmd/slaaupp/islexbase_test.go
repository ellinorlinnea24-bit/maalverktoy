package main

import (
	"bufio"
	"math/rand"
	"os"
	"strings"
	"testing"
)

// TestFinnStaderMotIndeksen les indeksen linja for linja og krev at
// halveringi finn kvar einaste nykel ho hev.
func TestFinnStaderMotIndeksen(t *testing.T) {
	b, ok := finnIslexBase()
	if !ok {
		t.Skip("ingen base")
	}
	f, err := os.Open(b.idx)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	type nyk struct{ maal, form, stader string }
	var alle []nyk
	les := bufio.NewScanner(f)
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		n, hale, _ := strings.Cut(les.Text(), "\t")
		m, st, ja := strings.Cut(hale, "\t")
		if ja {
			alle = append(alle, nyk{n, m, st})
		}
	}
	t.Logf("%d nyklar i indeksen", len(alle))

	r := rand.New(rand.NewSource(1))
	feil := 0
	prov := 4000
	for i := 0; i < prov; i++ {
		k := alle[r.Intn(len(alle))]
		st, err := b.finnStader(k.maal, k.form)
		if err != nil {
			t.Fatal(err)
		}
		if len(st) != len(tolkStader(k.stader)) {
			if feil < 10 {
				t.Errorf("ikkje funne: %s\t%s (venta %s, fekk %v)", k.maal, k.form, k.stader, st)
			}
			feil++
		}
	}
	t.Logf("%d av %d slo feil", feil, prov)

	// Nyklar som ikkje finst skal gjeva tomt, ikkje ein grannes stader.
	for _, k := range [][2]string{{"dan", "zzzzzz"}, {"swe", "bokzz"}, {"nno", ""}, {"xxx", "bok"}} {
		if st, _ := b.finnStader(k[0], k[1]); len(st) > 0 {
			t.Errorf("%s\t%s skulde vera tom, fekk %v", k[0], k[1], st)
		}
	}
}
