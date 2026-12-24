package main

// Upphavet og endingane til kvar ordklassa, i lookup.jsonl og i svaret til
// telefonen (SPEC.md, Lookups). Det er det same som lappen syner fraa
// /soga, og det vert hugsa i uppslagsminnet attmed tydingane. Difor stend
// det berre paa ord nokon hev trykt paa: ordi i ei bok ein tek med, vert
// ikkje spurde um upphavet (ahead.go).

import (
	"context"
	"slices"
	"strings"
	"time"
)

type wordHistory struct {
	Origins []lineOrigin `json:",omitempty"`
	Endings []lineEnding `json:",omitempty"`
	// Late: ei ordbok vanta. Det gjeld no, men neste gong spyr me att.
	Late bool `json:",omitempty"`
}

type lineOrigin struct {
	Class  string        `json:"class,omitempty"`
	Gender string        `json:"gender,omitempty"`
	Word   string        `json:"word,omitempty"` // grunnforma i dag
	Chain  []lineOldWord `json:"chain"`
}

// lineOldWord er eitt steg attende, det yngste fyrst som i chain.
type lineOldWord struct {
	uppslagsledd
	Time string `json:"time,omitempty"`
	// Weak: berre Wiktionary hev steget.
	Weak bool `json:"weak,omitempty"`
}

type lineEnding struct {
	Class  string   `json:"class,omitempty"`
	Gender string   `json:"gender,omitempty"`
	Lang   string   `json:"lang,omitempty"`
	Text   string   `json:"text"`  // «-en, -ar, -ane»
	Forms  []string `json:"forms"` // «dag, dagen, dagar, dagane»
}

// historyWait er berre nok til at eit upphav me alt hev, kjem med. Eit nytt
// vert henta medan telefonen syner tydingi, og hugsa til han spyr att.
var historyWait = 20 * time.Millisecond

// splitClass skil «namnord · hankjøn».
func splitClass(s string) (class, gender string) {
	class, gender, _ = strings.Cut(s, " · ")
	return class, gender
}

func historyOf(s Soga) *wordHistory {
	h := &wordHistory{Late: s.Late}
	for _, u := range s.Upphav {
		o := lineOrigin{Word: u.Ord}
		o.Class, o.Gender = splitClass(u.Klassa)
		for _, l := range u.Stamme {
			o.Chain = append(o.Chain, lineOldWord{
				uppslagsledd{l.Maal, l.Ord, l.Glose}, l.Tid, l.Svak})
		}
		h.Origins = append(h.Origins, o)
	}
	for _, t := range s.Boygning {
		text := t.Endingar()
		if text == "" {
			continue
		}
		e := lineEnding{Text: text, Forms: t.Former}
		e.Class, e.Gender = splitClass(t.Klassa)
		for i, lang := range t.Spaltor {
			if len(fyrsteFormer(t.Radar, i)) > 0 {
				e.Lang = lang
				break
			}
		}
		h.Endings = append(h.Endings, e)
	}
	return h
}

// origins er upphavet til kvar ordklassa. I dei danske bøkene kjenner
// uppslaget det alt, òg for dei andre ordi med same forma: soga er berre
// um det vanlegaste, so «lever» fekk verbet «leve» og ikkje leveri.
func (s Ordside) origins() []lineOrigin {
	var known, ut []lineOrigin
	if s.History != nil {
		known = s.History.Origins
	}
	for class, chain := range s.Chains {
		if slices.ContainsFunc(known, func(o lineOrigin) bool {
			return o.Class == class
		}) {
			continue
		}
		o := lineOrigin{Class: class}
		for _, k := range chain {
			o.Chain = append(o.Chain, lineOldWord{
				uppslagsledd: uppslagsledd{k.Maal, k.Ord, k.Tyding},
				Time:         maaltid[k.Maal]})
		}
		if len(o.Chain) > 0 {
			ut = append(ut, o)
		}
	}
	slices.SortFunc(ut, func(a, b lineOrigin) int {
		return strings.Compare(a.Class, b.Class)
	})
	return append(slices.Clone(known), ut...)
}

// sogaOf er soga til eit uppslag, som flisene syner henne.
func (b *Bibliotek) sogaOf(ctx context.Context, side Ordside, dict string,
	quotes bool) (Soga, bool) {
	if isForeign(dict) {
		return foreignSoga(side), side.Feil == ""
	}
	word := strings.ToLower(side.grunnform())
	if word == "" {
		return Soga{}, false
	}
	s, ok := b.soga(ctx, word, quotes)
	if dict == "non" {
		s = berreNorrønt(s, word)
	}
	now, there := b.minne.hent(dict + "|" + side.Ord)
	if ok && there && len(side.Kjelder) > 0 &&
		now.grunnform() == side.grunnform() {
		b.minne.addHistory(dict+"|"+side.Ord, historyOf(s))
	}
	return s, ok
}

// withHistory legg upphavet og endingane attaat svaret. ok er usant naar
// noko vantar endaa. Er s fraa fyrste umgangen, kann grunnforma vera feil,
// og upphavet lyt venta paa den neste.
func (b *Bibliotek) withHistory(ctx context.Context, s Ordside,
	book, lang string) (Ordside, bool) {
	dict := b.bokslag(book, lang)
	if isForeign(dict) || len(s.Kjelder) == 0 ||
		s.History != nil && !s.History.Late {
		return s, true
	}
	key := dict + "|" + s.Ord
	if isPrefetch(ctx) {
		key += "|prefetch" // eit trykk ventar ikkje paa dette
	}
	free := context.WithoutCancel(ctx)
	c := b.history.start(key, func() Ordside {
		done := s
		if s.Pending == 1 {
			done = b.lookUpNow(free, s.Ord, book, lang, 1)
		}
		ctx, stop := context.WithTimeout(free, lookupLimit)
		defer stop()
		done.History = nil
		if x, ok := b.sogaOf(ctx, done, dict, false); ok {
			done.History = historyOf(x)
		}
		return done
	})
	ctx, stop := context.WithTimeout(ctx, historyWait)
	defer stop()
	if !c.wait(ctx) || c.side.History == nil ||
		c.side.grunnform() != s.grunnform() {
		return s, false
	}
	s.History = c.side.History
	return s, !s.History.Late
}
