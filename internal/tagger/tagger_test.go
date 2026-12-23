package tagger

import (
	"slices"
	"strings"
	"testing"
)

// Det same ordet skifter klassa etter grannane sine.
func TestLes(t *testing.T) {
	for _, d := range []struct {
		maal, setning, ord, vil string
		tilbod                  []string
	}{
		{"nn", "Katten såg på meg .", "meg", "pronomen", nil},
		{"nn", "Katten såg på meg .", "på", "preposisjon", nil},
		{"nn", "Ho skal til byen .", "til", "preposisjon", nil},
		{"nn", "Eg har ei bok .", "ei", "determinativ", nil},
		{"nn", "Kva bok er det ?", "bok", "namnord", nil},
		{"nn", "Ho hadde gledd seg .", "gledd", "gjerningord",
			[]string{"namnord", "gjerningord"}},
		{"nn", "Me fekk ro .", "ro", "namnord",
			[]string{"namnord", "gjerningord"}},
		{"nb", "Hun liker å bake kaker .", "å", "bindeord", nil},
		{"da", "Han gik ud paa Isen .", "paa", "preposisjon", nil},
		{"nn", "Der kom Gvelmund gåande .", "Gvelmund", "namnord", nil},
	} {
		s := strings.Fields(d.setning)
		k := For(d.maal).Les(s, slices.Index(s, d.ord),
			d.tilbod)
		if len(k) == 0 || k[0] != d.vil {
			t.Errorf("%s: «%s» i «%s» er %v, vil ha %s", d.maal,
				d.ord, d.setning, k, d.vil)
		}
	}
}

// Kjenner ikkje tavla ordet, veg rekkja i ordbøkene med.
func TestTilbod(t *testing.T) {
	var d fordeling
	d[Namnord], d[Notid], d[Nemneform] = 0.5, 0.2, 0.2
	if k := rekkja(d, nil); k[0] != "namnord" {
		t.Errorf("utan tilbod: %v", k)
	}
	k := rekkja(d, []string{"gjerningord", "namnord"})
	if k[0] != "gjerningord" {
		t.Errorf("med tilbod: %v", k)
	}
}

func TestVanleg(t *testing.T) {
	if k := For("nn").Vanleg("På"); len(k) == 0 ||
		k[0] != "preposisjon" {
		t.Errorf("på er %v", k)
	}
	if k := For("nn").Vanleg("gvelvesnurr"); k != nil {
		t.Errorf("eit ukjent ord er %v", k)
	}
	// Norrønt hev ingi tavla, og daa segjer han ingenting.
	if t2 := For("non"); t2.Vanleg("ok") != nil ||
		t2.Les([]string{"ok"}, 0, nil) != nil {
		t.Error("norrønt fekk eit svar")
	}
}

func BenchmarkLes(b *testing.B) {
	s := strings.Fields(strings.Repeat("katten såg på meg og ", 8))
	t := For("nn")
	for b.Loop() {
		t.Les(s, 3, nil)
	}
}
