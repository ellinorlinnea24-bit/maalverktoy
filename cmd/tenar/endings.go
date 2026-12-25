package main

// Bøygningi paa den stutte maaten ordbøkene hev: «kvinne -a, -er, -ene».
// Ei form stend heil berre naar stomnen sjølv skifter: «bok -a, bøker,
// bøkene». Framsida paa kortet, flisa Bøygning og svaret til telefonen
// brukar alle dei same reglane.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const vowels = "aeiouyæøåäöáéíóúýǫǿœü"

// bareForm er forma utan merket fyre infinitiven.
func bareForm(f string) string {
	for _, p := range []string{"å ", "at ", "att "} {
		f = strings.TrimPrefix(f, p)
	}
	return f
}

// inflection er stomnen endingane i eitt paradigme vert sette til.
type inflection struct {
	base, stem string
	// loose: endingi kann byrja med ein konsonant («leve -de»). Elles er
	// det stomnen som skifter: «øyne» er ikkje «øy» med «-ne».
	loose bool
	// whole: smaaordi er ikkje stomn og ending: «de, dem», «min, mi».
	whole bool
}

// inflect finn stomnen. forms er alle formene i paradigmet, for det er dei
// som syner kvar stomnen sluttar.
func inflect(class, base string, forms []string) inflection {
	class, _ = splitClass(class)
	base = bareForm(base)
	in := inflection{base: base, stem: base, loose: true,
		whole: smallWord(class)}
	last, n := utf8.DecodeLastRuneInString(base)
	cut := base[:len(base)-n]
	if !strings.ContainsAny(strings.ToLower(cut), vowels) {
		return in // «tre», «gå», «be»
	}
	switch last {
	case 'e':
		// «kafe, kafeen»: e-en høyrer til stomnen.
		if slices.ContainsFunc(forms, func(f string) bool {
			return strings.HasPrefix(f, base+"e")
		}) {
			return in
		}
	case 'a':
		// «jenta, jentor», men «sofa, sofaen».
		if !slices.ContainsFunc(forms, func(f string) bool {
			rest, ok := strings.CutPrefix(f, cut)
			return ok && !strings.HasPrefix(f, base) &&
				startsWithVowel(rest)
		}) {
			return in
		}
	case 'r', 'n', 'l', 's':
		// «hestr, hest» og «steinn, stein»: nominativen hev ending. Det
		// hev berre namnordi: «open» er ikkje «ope» med «-n».
		if class != "" && class != "namnord" ||
			!slices.Contains(forms, cut) {
			return in
		}
		in.stem = cut
		return in
	default:
		return in
	}
	in.stem, in.loose = cut, class == "gjerningord"
	return in
}

func startsWithVowel(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return strings.ContainsRune(vowels, unicode.ToLower(r))
}

// short er endingi i forma f, eller heile forma naar stomnen skifter.
func (in inflection) short(f string) string {
	if a, b, ok := strings.Cut(f, " eller "); ok {
		return in.short(a) + " eller " + in.short(b)
	}
	f = bareForm(f)
	rest, ok := strings.CutPrefix(f, in.stem)
	switch {
	case f == in.base:
		return "–"
	case in.whole || !ok || rest == "" ||
		!in.loose && !startsWithVowel(rest):
		return f
	}
	return "-" + rest
}

func (in inflection) all(forms []string) []string {
	ut := make([]string, len(forms))
	for i, f := range forms {
		ut[i] = in.short(f)
	}
	return ut
}

// shortForms er dei tri fyrste formene etter grunnforma, som paa framsida.
func shortForms(class string, forms []string) string {
	if len(forms) < 2 {
		return ""
	}
	in := inflect(class, forms[0], forms)
	return strings.Join(in.all(forms[1:min(4, len(forms))]), ", ")
}

func (t SogaTabell) Endingar() string {
	return shortForms(t.Klassa, t.Former)
}

// Base er ordet endingane høyrer til. Dei gjev berre meining attmed det:
// «-en» av «snik» er ikkje «snig-en».
func (t SogaTabell) Base() string {
	if len(t.Former) == 0 {
		return ""
	}
	return bareForm(t.Former[0])
}

// Whole er dei same formene heile, med grunnforma, til eit kort som hev eit
// anna ord øvst.
func (t SogaTabell) Whole() string {
	if len(t.Former) < 2 {
		return ""
	}
	var ut []string
	for _, f := range t.Former[:min(4, len(t.Former))] {
		ut = append(ut, bareForm(f))
	}
	return strings.Join(ut, ", ")
}

// hasBase segjer um rada er grunnforma. Vantar ho i ei spalta, stend
// formene heile der: «-i» segjer ingen ting utan «bok».
func (r SogaRad) hasBase() bool {
	switch r.Namn {
	case "eintal bunde", "fleirtal ubunde", "fleirtal bunde", "presens",
		"preteritum", "perfektum partisipp", "imperativ", "inkjekjøn",
		"bunde form", "fleirtal", "komparativ", "superlativ":
		return false
	}
	return true
}

// column er alle formene i spalta i.
func (t SogaTabell) column(i int) (forms []string) {
	for _, r := range t.Radar {
		if i < len(r.Ruter) {
			for _, f := range r.Ruter[i] {
				forms = append(forms, bareForm(f))
			}
		}
	}
	return forms
}

// Paradigme er bøygningi i eitt maal, ei form per rad. Grunnforma stend
// heil, og dei andre som endingar.
func (t SogaTabell) Paradigme() []Paradigme {
	var ut []Paradigme
	for i, m := range t.Spaltor {
		p := Paradigme{Maal: m}
		var in *inflection
		for _, r := range t.Radar {
			if i >= len(r.Ruter) || len(r.Ruter[i]) == 0 {
				continue
			}
			f := r.Ruter[i]
			if in != nil {
				f = in.all(f)
			} else if len(p.Radar) == 0 && r.hasBase() {
				x := inflect(t.Klassa, f[0], t.column(i))
				in = &x
			}
			p.Radar = append(p.Radar, Formrad{r.Vis, f[0],
				strings.Join(slices.Compact(f[1:]), ", "), r.Ny})
		}
		if len(p.Radar) > 0 {
			ut = append(ut, p)
		}
	}
	return ut
}

// Short er kasusrutone som endingar. Den fyrste er ordet sjølv, og stend
// heil.
func (k Kasus) Short() []SogaRad {
	var forms []string
	for _, r := range k.Radar {
		for _, c := range r.Ruter {
			forms = append(forms, c...)
		}
	}
	in := inflect("", k.Ord, forms)
	ut := slices.Clone(k.Radar)
	for i := range ut {
		ut[i].Ruter = slices.Clone(ut[i].Ruter)
		for j, c := range ut[i].Ruter {
			if i > 0 || j > 0 {
				ut[i].Ruter[j] = in.all(c)
			}
		}
	}
	return ut
}

// lead gjev formene i den fyrste spalta som bøygjer ordet i yverskrifti,
// og maalet hennar. «jente» skal ikkje faa «jentor» fraa landsmaalet.
func (t SogaTabell) lead(word string) ([]string, string) {
	rows := t.Radar
	if strings.HasPrefix(t.Klassa, "kjenneord") {
		// Attmed eit kjenneord stend gradbøygjingi.
		rows = slices.DeleteFunc(slices.Clone(rows),
			func(r SogaRad) bool {
				return r.Namn != "positiv" &&
					r.Namn != "komparativ" && r.Namn != "superlativ"
			})
	}
	var forms []string
	var lang string
	best := 0
	for i, m := range t.Spaltor {
		f := fyrsteFormer(rows, i)
		if len(f) == 0 {
			continue
		}
		score := 1
		if len(rows[0].Ruter) > i && len(rows[0].Ruter[i]) > 0 &&
			rows[0].hasBase() {
			score = 2
			if len(f) > 1 && slices.ContainsFunc(rows[0].Ruter[i],
				func(x string) bool {
					return strings.EqualFold(bareForm(x), word)
				}) {
				score = 3
			}
		}
		if score > best {
			forms, lang, best = f, m, score
		}
	}
	return forms, lang
}
