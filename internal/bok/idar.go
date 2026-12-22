package bok

// Idane paa blokkene. Merke, merknader, kort og leseplassar peikar paa
// ei blokk, so id-en hennar lyt standa um boki vert lesi inn paa nytt
// med ein betre tolk eller ein retta tekst. Tavla held difor id-en og
// eit fingeravtrykk av kvar blokk i kvar bok, og ei ny innlesing vert
// lagd attmed den gamle: like blokker held id-en sin, ei blokk som er
// retta paa staden sin òg, og berre nye blokker fær nye id-ar.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// idtavle er det som er lagra for éi bok.
type idtavle struct {
	// Neste er det neste nummeret i kvar del. Eit nummer vert aldri
	// gjeve tvo gonger, òg naar blokki er burte.
	Neste   map[string]int `json:"next"`
	Blokker []idline       `json:"blocks"`
}

type idline struct {
	Id    string `json:"id"`
	Merke string `json:"h"`
}

// GjevIdar set id paa kvar blokk i boki, og skriv tavla i mappa um noko
// er nytt. Tom mappe: id-ane vert som fyrste gongen.
func GjevIdar(b *Bok, mappe string) error {
	t := idtavle{Neste: map[string]int{}}
	sti := filepath.Join(mappe, b.Id+".json")
	if mappe != "" {
		raatt, err := os.ReadFile(sti)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		default:
			if err := json.Unmarshal(raatt, &t); err != nil {
				// Ikkje skriv yver ei tavle som ikkje let seg lesa:
				// daa hadde alle merke mist staden sin.
				return fmt.Errorf("%s: %w", sti, err)
			}
			if t.Neste == nil {
				t.Neste = map[string]int{}
			}
		}
	}
	ny := t.gjev(b)
	b.bindNotar()
	if !ny || mappe == "" {
		return nil
	}
	raatt, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(mappe, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(sti+".tmp", raatt, 0o644); err != nil {
		return err
	}
	return os.Rename(sti+".tmp", sti)
}

// bindNotar skriv i kvart notemerke kvar noti stend, no daa ho hev id.
func (b *Bok) bindNotar() {
	del := map[*Blokk]string{}
	for i := range b.Delar {
		for _, bl := range b.Delar[i].Blokker {
			if bl.Slag == Note {
				del[bl] = b.Delar[i].Id
			}
		}
	}
	for i := range b.Delar {
		for _, bl := range b.Delar[i].Blokker {
			bl.Notemerke(func(n *NoteRef) {
				if id := del[n.Til]; id != "" {
					n.Part, n.Block = id, n.Til.Id
				}
			})
		}
	}
}

// Notemerke gjeng gjenom merki i blokki, dei i rutone i ein tabell òg.
func (b *Blokk) Notemerke(f func(*NoteRef)) {
	for i := range b.Bitar {
		if n := b.Bitar[i].Note; n != nil {
			f(n)
		}
	}
	for _, r := range b.Rader {
		for _, c := range r {
			for i := range c.Bitar {
				if n := c.Bitar[i].Note; n != nil {
					f(n)
				}
			}
		}
	}
}

// Bilete gjeng gjenom bileti i blokki.
func (b *Blokk) Bilete(f func(*Picture)) {
	bitar := func(v []Bit) {
		for i := range v {
			if p := v[i].Picture; p != nil {
				f(p)
			}
		}
	}
	if b.Picture != nil {
		f(b.Picture)
	}
	bitar(b.Bitar)
	for _, r := range b.Rader {
		for _, c := range r {
			bitar(c.Bitar)
		}
	}
}

// gjev set id-ane og segjer um tavla vart endra.
func (t *idtavle) gjev(b *Bok) bool {
	type stad struct {
		bl  *Blokk
		del string
	}
	var nye []stad
	var merke []string
	for i := range b.Delar {
		for _, bl := range b.Delar[i].Blokker {
			nye = append(nye, stad{bl, b.Delar[i].Id})
			merke = append(merke, bl.merke())
		}
	}
	gamle := make([]string, len(t.Blokker))
	for i, l := range t.Blokker {
		gamle[i] = l.Merke
	}
	til := jamfør(gamle, merke)
	ut := make([]idline, len(nye))
	endra := len(nye) != len(gamle)
	for i, n := range nye {
		if g := til[i]; g >= 0 {
			n.bl.Id = t.Blokker[g].Id
			endra = endra || g != i || gamle[g] != merke[i]
		} else {
			t.Neste[n.del]++
			n.bl.Id = fmt.Sprintf("%s.b%d", n.del, t.Neste[n.del])
			endra = true
		}
		ut[i] = idline{n.bl.Id, merke[i]}
	}
	t.Blokker = ut
	return endra
}

// jamfør gjev for kvar ny blokk kva for ei gamal ho er, eller -1.
// Rekkjefylgja held: tvo par kryssar aldri kvarandre.
func jamfør(g, n []string) []int {
	til := make([]int, len(n))
	for i := range til {
		til[i] = -1
	}
	para(g, n, 0, 0, til)
	return til
}

// storst er det største gapet me gjeng gjenom rute for rute.
const storst = 4_000_000

func para(g, n []string, g0, n0 int, til []int) {
	for len(g) > 0 && len(n) > 0 && g[0] == n[0] {
		til[n0] = g0
		g, n, g0, n0 = g[1:], n[1:], g0+1, n0+1
	}
	for len(g) > 0 && len(n) > 0 && g[len(g)-1] == n[len(n)-1] {
		til[n0+len(n)-1] = g0 + len(g) - 1
		g, n = g[:len(g)-1], n[:len(n)-1]
	}
	if len(g) == 0 || len(n) == 0 {
		return
	}
	var par [][2]int
	if len(g)*len(n) <= storst {
		par = sams(g, n)
	} else {
		par = eineste(g, n)
	}
	if len(par) == 0 {
		// Ingen er like. Er dei jamt mange, er det dei same blokkene
		// med retta tekst.
		if len(g) == len(n) {
			for i := range n {
				til[n0+i] = g0 + i
			}
		}
		return
	}
	a, b := 0, 0
	for _, p := range par {
		para(g[a:p[0]], n[b:p[1]], g0+a, n0+b, til)
		til[n0+p[1]] = g0 + p[0]
		a, b = p[0]+1, p[1]+1
	}
	para(g[a:], n[b:], g0+a, n0+b, til)
}

// sams er den lengste sams rekkja av dei tvo.
func sams(g, n []string) [][2]int {
	b := len(n) + 1
	l := make([]int32, (len(g)+1)*b)
	for i := len(g) - 1; i >= 0; i-- {
		for j := len(n) - 1; j >= 0; j-- {
			if g[i] == n[j] {
				l[i*b+j] = l[(i+1)*b+j+1] + 1
			} else {
				l[i*b+j] = max(l[(i+1)*b+j], l[i*b+j+1])
			}
		}
	}
	var ut [][2]int
	for i, j := 0, 0; i < len(g) && j < len(n); {
		switch {
		case g[i] == n[j]:
			ut = append(ut, [2]int{i, j})
			i, j = i+1, j+1
		case l[(i+1)*b+j] >= l[i*b+j+1]:
			i++
		default:
			j++
		}
	}
	return ut
}

// eineste er blokkene som finst nett éin gong paa kvar side, i den
// lengste rekkja som stig paa baae. Dei deler eit stort gap i smaa.
func eineste(g, n []string) [][2]int {
	tel := func(v []string) map[string]int { // plassen, eller -1
		m := map[string]int{}
		for i, s := range v {
			if _, ok := m[s]; ok {
				m[s] = -1
			} else {
				m[s] = i
			}
		}
		return m
	}
	mg, mn := tel(g), tel(n)
	var par [][2]int
	for i, s := range g {
		if j, ok := mn[s]; ok && j >= 0 && mg[s] >= 0 {
			par = append(par, [2]int{i, j})
		}
	}
	// Lengste stigande rekkja etter plassen i n.
	var topp []int // topp[k]: siste paret i ei rekkja paa k+1
	fyre := make([]int, len(par))
	for i, p := range par {
		a, b := 0, len(topp)
		for a < b {
			m := (a + b) / 2
			if par[topp[m]][1] < p[1] {
				a = m + 1
			} else {
				b = m
			}
		}
		fyre[i] = -1
		if a > 0 {
			fyre[i] = topp[a-1]
		}
		if a == len(topp) {
			topp = append(topp, i)
		} else {
			topp[a] = i
		}
	}
	if len(topp) == 0 {
		return nil
	}
	ut := make([][2]int, len(topp))
	for i, k := topp[len(topp)-1], len(topp)-1; k >= 0; k-- {
		ut[k] = par[i]
		i = fyre[i]
	}
	return ut
}
