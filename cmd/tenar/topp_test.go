package main

import "testing"

func proveryggen(ord []int, bolk []string) *hyllebok {
	bk := &hyllebok{Id: "prove", Tittel: "Prøvebok: ei soge"}
	for i, n := range ord {
		d := bokdel{Tittel: "Del", Namn: "Den lange delen", Ord: n}
		if bolk != nil {
			d.Bolk = bolk[i]
		}
		bk.Delar = append(bk.Delar, d)
	}
	bk.Ord = bk.ordFyre(len(bk.Delar))
	return bk
}

func TestRyggnamn(t *testing.T) {
	bk := proveryggen([]int{10, 30}, nil)
	kapittel := toppdata{Bok: bk, Del: 1}
	if n := kapittel.Namn(); n != (brote{"", "Prøvebok"}) {
		t.Errorf("namnet paa ryggen: %q", n)
	}
	if kapittel.Prosent() != 25 {
		t.Errorf("kapittel: %d %%", kapittel.Prosent())
	}

	blad := toppdata{Bok: bk, Del: -1}
	if blad.Merkt() {
		t.Error("tittelbladet hev band fyrr ein hev lese")
	}
	blad.Stad = &lesestad{Del: 1, Brok: 0.5}
	rader := blad.Bitar()
	if blad.Prosent() != 63 || !blad.Merkt() || !rader[0].Lesen ||
		!rader[1].Her || rader[1].No {
		t.Errorf("bokmerket: %d %%, %+v", blad.Prosent(), rader)
	}

	// Ein artikkel syner kvar han kjem ifraa.
	art := toppdata{Bok: bk, Kjelde: "Den nye avisa"}
	if n := art.Namn(); n != (brote{"Den nye ", "avisa"}) {
		t.Errorf("artikkelen: %q", n)
	}
}
