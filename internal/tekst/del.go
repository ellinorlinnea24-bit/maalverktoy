package tekst

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Peikar er ei overskrift ein kan hoppe til inne i ein del.
type Peikar struct {
	Ankar  string
	Tittel string
	// Same stigen som Overskriftsnivå gjev: 2 = seksjon,
	// 3 = storbokstav, 4 = underseksjon, 5 = mellomtittel.
	Nivå int
}

// Del er ein overbolk av verket - ei Afdeling, eit Tillæg eller ein av
// bolkane framanfor - med alt som høyrer under. Kvar del er eitt ark.
// Seksjonane inne i han er ikkje eigne ark, men hoppmål i registeret.
type Del struct {
	Id      int
	Nivå    int // 1 = Afdeling, 2 = seksjon
	Tittel  string
	Titlar  []Peikar // overskrifter inne i delen
	Paragr  []string // §-nummera som står i delen
	Blokker []Blokk
}

// DelOpp grupperer blokkene i lesbare delar. Ein ny del byrjar ved kvar
// Afdeling og kvar romartal-seksjon; alt anna fell inn under den delen
// som står føre. Kvar overskrift inne i delen får eit ankerpunkt, so ho
// kan naaast frå registeret.
func DelOpp(blokker []Blokk) []Del {
	var delar []Del

	ny := func(nivå int, tittel string) {
		delar = append(delar, Del{
			Id:     len(delar),
			Nivå:   nivå,
			Tittel: tittel,
		})
	}

	leggTil := func(b Blokk) {
		if len(delar) == 0 {
			ny(1, TitlePage)
		}
		d := &delar[len(delar)-1]

		if b.Slag == Paragraf {
			d.Paragr = append(d.Paragr, b.Nummer)
		}
		d.Blokker = append(d.Blokker, b)
	}

	for i := 0; i < len(blokker); i++ {
		b := blokker[i]
		switch b.Slag {
		case Afdeling:
			// Afdeling-overskrifta står på éi linje og namnet på neste
			// ("Førſte Afdeling." / "Lydlære."), so vi slår dei saman
			// til éin tittel og syner namnet som undertittel i staden
			// for som ei laus mellomoverskrift.
			// Berre Afdeling og Tillæg har namnet sitt på linja under
			// ("Førſte Afdeling." / "Lydlære."). Fortale, Indledning og
			// dei andre framanfor-bolkane står med namnet sitt åleine.
			if harNamnelinje(b.Tittel) && i+1 < len(blokker) && blokker[i+1].Slag == Mellomtittel {
				b.Undertittel = blokker[i+1].Tittel
				i++
			}
			tittel := b.Tittel
			if b.Undertittel != "" {
				tittel = fmt.Sprintf("%s · %s", b.Tittel, b.Undertittel)
			}
			ny(1, tittel)
			leggTil(b)
		default:
			leggTil(b)
		}
	}

	for i := range delar {
		delar[i].Titlar = titlarMedInnhald(&delar[i])
	}
	return utanTomme(delar)
}

// titlarMedInnhald plukkar ut dei overskriftene ein kan hoppe til: dei
// som faktisk har tekst under seg. Linjene paa tittelbladet - forfattar,
// verk, stad - er sette som overskrifter i Word-fila, men det staar
// ingenting under dei, so dei høyrer ikkje heime i navigasjonen.
func titlarMedInnhald(d *Del) []Peikar {
	var ut []Peikar
	for i, b := range d.Blokker {
		// Nivaaet kjem frå Overskriftsnivå, ikkje frå ein eigen switch
		// her: stigen stod skriven to gonger i same fila, og eit nytt
		// nivaa maatte inn paa baae stader for aa verke.
		nivå := Overskriftsnivå(b.Slag)
		if nivå < 2 {
			continue
		}
		// Kvar overskrift faar eit ankar, uansett om ho hamnar i
		// registeret - elles kjem ho ut med id="" og kan ikkje naaast
		// med ei lenke i det heile.
		ankar := fmt.Sprintf("t%d-%d", d.Id, i)
		d.Blokker[i].Ankar = ankar

		// I registeret høyrer berre dei nummererte heime - dei
		// unummererte er overskrifter i teksten, ikkje punkt ein blar
		// etter - og berre dei som faktisk har tekst under seg.
		if b.Nummer == "" || (nivå > 2 && !harInnhald(d.Blokker[i+1:], nivå)) {
			continue
		}
		tittel := b.Tittel
		if b.Nummer != "" {
			tittel = b.Nummer + Skiljeteikn(b.Nummer) + " " + b.Tittel
		}
		ut = append(ut, Peikar{Ankar: ankar, Tittel: tittel, Nivå: nivå})
	}
	return ut
}

// harInnhald ser om overskrifta har noko under seg før neste overskrift
// paa same eller høgare nivaa - anten brødtekst, eller ei overskrift eit
// hakk lenger ned. Det siste maa vera med: «A. Afledede Subſtantiver»
// har ikkje ei einaste line tekst under seg, berre «a) Subſt. af Verbum»
// og syskena hennar - og med ein rein tekstprøve fall difor heile det
// mellomste nivaaet ut av registeret.
func harInnhald(etter []Blokk, nivå int) bool {
	for _, b := range etter {
		if n := Overskriftsnivå(b.Slag); n > 0 {
			if n <= nivå {
				return false
			}
			return true
		}
		switch b.Slag {
		case Brødtekst, Paragraf, Merknad, Avsnitt, Oppsett, Oppslag, Døme, Listepunkt, Underpunkt:
			return true
		}
	}
	return false
}

// Skiljeteikn gjev teiknet boka set etter eit nummer. Forma paa nummeret
// avgjer, ikkje slaget det høyrer til: romartal, arabiske tal og store
// bokstavar faar punktum - «I.», «1.», «A.» - og smaa bokstavar parentes,
// «a)». Regelen stod som ei liste over slag, og daa fall dei arabisk
// nummererte underseksjonane utanfor: «1. Præſens kort» kom i registeret
// som «1) Præſens kort», og likeins «2)» og «3)» under B. Den ſvage
// Bøining. Teiknet blir sett paa to stader - her og i malen - so dei maa
// hente det frå same staden.
func Skiljeteikn(nummer string) string {
	r := []rune(nummer)
	if len(r) == 1 && unicode.IsLower(r[0]) {
		return ")"
	}
	return "."
}

// Overskriftsnivå gjev nivaaet til ei overskrift, og 0 for alt anna.
func Overskriftsnivå(s Bolkslag) int {
	switch s {
	case Afdeling:
		return 1
	case Seksjon:
		return 2
	case Storbokstav:
		return 3
	case Underseksjon:
		return 4
	case Mellomtittel:
		return 5
	}
	return 0
}

// utanTomme fjernar bolkar som korkje har tekst eller underbolkar. Boka
// si eiga innhaldsliste er ein slik: sjølve listeoppføringane er
// Word-felt som ikkje ber tekst, og navigasjonen vaar gjer same nytta.
// Ei Afdeling har derimot ofte berre tittelen sin, av di teksten ligg i
// seksjonane under henne - henne skal vi halde paa.
func utanTomme(delar []Del) []Del {
	var ut []Del
	for i, d := range delar {
		harBorn := i+1 < len(delar) && delar[i+1].Nivå > d.Nivå
		// Tittelbladet staar sjølv om det ikkje har brødtekst: sida er
		// sett for seg. Elles fell bolkar utan tekst og utan underbolkar
		// bort - som den fyrste «Føreord (1997)», som berre er ei
		// oppføring i 1997-utgåva si eiga vesle innhaldsliste framme.
		if i > 0 && !d.HarTekst() && !harBorn {
			continue
		}
		d.Id = len(ut)
		// Berre delnummeret skal skrivast om her, ikkje løpenummeret.
		// Med "i" - plassen i titteltavla - fekk registeret ei heilt
		// anna nummerrekkje enn blokkene i teksten: registeret talde
		// 0, 1, 2 ... medan overskriftene bar blokkindeksen sin, 2, 16,
		// 49 ... So peika 52 av 60 lenkjer i innhaldslista paa eit ankar
		// som ikkje fanst, og dei aatte som traff, traff feil overskrift.
		for i := range d.Titlar {
			d.Titlar[i].Ankar = fmt.Sprintf("t%d-%d", d.Id, ankarNr(d.Titlar[i].Ankar))
		}
		for i := range d.Blokker {
			if d.Blokker[i].Ankar != "" {
				d.Blokker[i].Ankar = fmt.Sprintf("t%d-%d", d.Id, ankarNr(d.Blokker[i].Ankar))
			}
		}
		ut = append(ut, d)
	}
	return ut
}

// ankarNr hentar løpenummeret ut av eit ankar på forma "t<del>-<nr>".
func ankarNr(ankar string) int {
	if i := strings.LastIndex(ankar, "-"); i >= 0 {
		n, err := strconv.Atoi(ankar[i+1:])
		if err == nil {
			return n
		}
	}
	return 0
}

// TitlePage er namnet paa den fyrste bolken: det som stend fyre den
// fyrste yverskrifti.
const TitlePage = "Tittelblad"

// HarTekst seier om bolken har anna enn overskrifter. Ei Afdeling har
// ofte berre namnet sitt, av di teksten ligg i seksjonane under henne.
func (d Del) HarTekst() bool {
	for _, b := range d.Blokker {
		// Overskriftsnivået avgjer, ikkje ei eiga liste over slag: den
		// lista gløymde Storbokstav, so ein del som berre hadde ei
		// «A.»-overskrift i seg vart rekna for aa ha tekst og mista
		// deltittelsida si.
		if Overskriftsnivå(b.Slag) == 0 {
			return true
		}
	}
	return false
}

// ParagrafIndeks seier kva del kvart §-nummer står i, so ein kan hoppe
// rett til ein paragraf utan å vite kva bolk han høyrer til.
func ParagrafIndeks(delar []Del) map[string]int {
	ut := map[string]int{}
	for _, d := range delar {
		for _, nr := range d.Paragr {
			if _, finst := ut[nr]; !finst {
				ut[nr] = d.Id
			}
		}
	}
	return ut
}

func harNamnelinje(tittel string) bool {
	return reAfdeling.MatchString(tittel) || reAfdeling.MatchString(tittel+".")
}
