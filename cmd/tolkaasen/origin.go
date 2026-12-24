package main

import (
	"regexp"
	"sort"
	"strings"
)

var (
	oldNorse  = regexp.MustCompile(`G\. ?N\. `)
	compare   = regexp.MustCompile(`[Jj]f\. $`)
	norseWord = regexp.MustCompile(`^([\p{L}-]+)(?: \(([^()]+)\))?`)
)

// findEtymon finds the first Old Norse word that is given as the same
// word as this one. «Jf. G.N.» only compares, and a word that does not
// begin alike is another word: «men» has «G.N. enn».
func findEtymon(s styled, word string) *Etymon {
	for _, m := range oldNorse.FindAllStringIndex(s.text, -1) {
		if compare.MatchString(s.text[:m[0]]) {
			continue
		}
		rest := s.from(m[1])
		n := 0
		for n < len(rest.text) && rest.style[n]&italic != 0 {
			n++
		}
		quoted := strings.TrimSpace(rest.text[:n])
		if n == 0 {
			// Short words are sometimes in plain type: «G.N. á.»
			w := norseWord.FindStringSubmatch(rest.text)
			if w == nil || len(w[1]) == len(rest.text) ||
				!strings.ContainsAny(rest.text[len(w[1]):][:1], ".,;)") {
				continue
			}
			if !beginsAlike(word, w[1]) {
				continue
			}
			return &Etymon{Ord: w[1]}
		}
		w := norseWord.FindStringSubmatch(quoted)
		if w == nil {
			continue
		}
		// More words after the first make it a phrase: «til húsanna».
		after := quoted[len(w[0]):]
		if strings.HasPrefix(after, " ") || !beginsAlike(word, w[1]) {
			continue
		}
		e := &Etymon{Ord: w[1]}
		for _, f := range strings.Split(w[2], ",") {
			if f = strings.TrimSpace(f); wordOnly.MatchString(f) {
				e.Hovudformer = append(e.Hovudformer, f)
			}
		}
		return e
	}
	return nil
}

// firstSound maps the start of a word to one letter, the same for Old
// Norse and Aasen's Norwegian where the sound changed regularly.
func firstSound(word string) byte {
	w := strings.ToLower(word)
	for _, p := range []struct{ start, sound string }{
		{"hv", "k"}, {"hl", "l"}, {"hr", "r"}, {"hn", "n"},
		{"vr", "r"}, {"vl", "l"}, {"þ", "t"}, {"kv", "k"},
		{"kn", "n"}, {"gn", "n"}, {"hj", "j"}, {"gj", "g"},
	} {
		if strings.HasPrefix(w, p.start) {
			return p.sound[0]
		}
	}
	if w == "" || strings.IndexByte("bcdfghjklmnpqrstvwxz", w[0]) < 0 {
		return 'a' // any vowel
	}
	return w[0]
}

func beginsAlike(word, norse string) bool {
	a, b := firstSound(word), firstSound(norse)
	norse = strings.ToLower(norse)
	return a == b ||
		a == 'd' && strings.HasPrefix(norse, "þ") || // du, þú
		a == 'h' && strings.HasPrefix(norse, "hv") // hokken, hvatki
}

// places are the districts Aasen names, as he shortens them.
var places = []string{
	"B. Stift", "Berg.", "Buskr.", "Fosen", "Gbr.", "Guldalen", "Hall.",
	"Hard.", "Hedm.", "Helg.", "Indh.", "Indr.", "Jarlsberg", "Jæd.",
	"Lister", "Lof.", "Mandal", "Namd.", "Ndm.", "Nedenæs", "Nfj.", "Nhl.",
	"Nordl.", "Nordre Berg.", "Num.", "Ork.", "Rbg.", "Ringerike", "Rom.",
	"Romsd.", "Ryf.", "Sdm.", "Selbu", "Senjen", "Sfj.", "Shl.", "Smaal.",
	"Sogn", "Solør", "Søndre Berg.", "Sæt.", "Tel.", "Toten", "Trondh.",
	"Vald.", "Voss", "Østerd.", "Østl.",
}

var placeName = func() *regexp.Regexp {
	names := append([]string(nil), places...)
	sort.Slice(names, func(i, j int) bool {
		return len(names[i]) > len(names[j])
	})
	for i, n := range names {
		names[i] = regexp.QuoteMeta(n)
	}
	return regexp.MustCompile(strings.Join(names, "|"))
}()

var betweenPlaces = regexp.MustCompile(`^(?:[ ,.]|og|samt)*$`)

// findPlaces lists where the word is used. Places right after a bold or
// quoted word tell where that form is used, and are left out.
func findPlaces(s styled) []string {
	var out []string
	seen := map[string]bool{}
	last, skip := -1, false
	for _, m := range placeName.FindAllStringIndex(s.text, -1) {
		if m[0] > 0 && !strings.ContainsAny(s.text[m[0]-1:m[0]], " (") {
			continue
		}
		if last < 0 || !betweenPlaces.MatchString(s.text[last:m[0]]) {
			skip = afterForm(s.to(m[0]))
		}
		last = m[1]
		if name := s.text[m[0]:m[1]]; !skip && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func afterForm(s styled) bool {
	t := strings.TrimRight(s.text, " ,(")
	if strings.HasSuffix(t, ")") {
		if i := strings.LastIndex(t, "("); i >= 0 {
			t = strings.TrimRight(t[:i], " ,")
		}
	}
	return t != "" && (strings.HasSuffix(t, "”") ||
		s.style[len(t)-1]&bold != 0)
}
