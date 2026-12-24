package main

import (
	"slices"
	"testing"
)

// harForm seier um forma er med i ei av bylgjone, og i kva.
func harForm(b [][]string, f string) int {
	for i, bl := range b {
		if slices.Contains(bl, f) {
			return i
		}
	}
	return -1
}

func TestKandidatar(t *testing.T) {
	for _, c := range []struct {
		ord, form string
		bylgja    int
	}{
		{"juletræet", "juletræet", 0},
		{"Bøiningsformer", "bøjningsformer", 0},
		{"paa", "på", 0},
		{"ydertøjet", "ydertøj", 1},
		{"lukker", "lukke", 1},
		{"pyntede", "pynte", 1},
		{"iaften", "aften", 1},
		{"tilhøjre", "højre", 1},
		{"hvormeget", "meget", 1},
		{"lærkefuglen", "fuglen", 2},
	} {
		b := kandidatar(c.ord)
		if g := harForm(b, c.form); g != c.bylgja {
			t.Errorf("%s: %s i bylgja %d, vil ha %d (%v)",
				c.ord, c.form, g, c.bylgja, b)
		}
		for _, bl := range b {
			if len(bl) > fleireForm {
				t.Errorf("%s: %d former", c.ord, len(bl))
			}
		}
	}
}

func TestRettOrd(t *testing.T) {
	for inn, ut := range map[string]string{
		"Forſkjel": "forskjel", "Nora": "nora", "NORA": "NORA",
	} {
		if g := rettOrd(inn); g != ut {
			t.Errorf("rettOrd(%q) = %q, vil ha %q", inn, g, ut)
		}
	}
}
