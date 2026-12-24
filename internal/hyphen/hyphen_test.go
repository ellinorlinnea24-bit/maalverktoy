package hyphen

import (
	"encoding/json"
	"strings"
	"testing"

	"aasen/vectors"
)

func mark(text string) string {
	var s strings.Builder
	from := 0
	for _, at := range For("nn").Breaks(text) {
		s.WriteString(text[from:at] + "|")
		from = at
	}
	return s.String() + text[from:]
}

// The phone reader runs the same examples from the same file.
func TestExamples(t *testing.T) {
	var f struct{ Examples []struct{ In, Out string } }
	if err := json.Unmarshal(vectors.Hyphenation, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Examples) < 20 {
		t.Errorf("%d examples", len(f.Examples))
	}
	for _, x := range f.Examples {
		if got := mark(x.In); got != x.Out {
			t.Errorf("%q: got %q, want %q", x.In, got, x.Out)
		}
	}
}

// Every word on our own list is split as it is written there.
func TestOwnWords(t *testing.T) {
	var f struct {
		Words         []string
		Before, After int
	}
	if err := json.Unmarshal(vectors.Hyphenation, &f); err != nil {
		t.Fatal(err)
	}
	for i, w := range f.Words {
		if i > 0 && f.Words[i-1] >= w {
			t.Errorf("%s stands after %s", w, f.Words[i-1])
		}
		whole := strings.ReplaceAll(w, "-", "")
		got := map[int]bool{}
		for _, at := range For("nn").Breaks(whole + " ja") {
			got[len([]rune(whole[:at]))] = true
		}
		n := len([]rune(whole))
		for _, at := range hyphens(w) {
			if at >= f.Before && at <= n-f.After && !got[at] {
				t.Errorf("%s: %s", w, mark(whole))
			}
		}
	}
}

func TestOtherLanguages(t *testing.T) {
	for _, lang := range []string{"", "nb", "da", "non", "en"} {
		if For(lang) != nil {
			t.Errorf("%q has rules", lang)
		}
	}
}

func TestMerge(t *testing.T) {
	for _, x := range []struct{ own, others, want []int }{
		{[]int{5}, []int{3, 6, 9}, []int{3, 5, 9}},
		{[]int{3, 7}, []int{2, 4, 6, 8}, []int{3, 7}},
		{[]int{5}, nil, []int{5}},
		{nil, []int{4}, []int{4}},
	} {
		got := merge(x.own, x.others)
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(x.want)
		if string(a) != string(b) {
			t.Errorf("%v + %v: %s", x.own, x.others, a)
		}
	}
}
