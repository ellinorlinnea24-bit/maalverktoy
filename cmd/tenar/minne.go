package main

// Uppslagsminnet: kvart ord som er slege upp, med svaret, i minnet og
// paa disk. Same ordet andre gongen kjem med ein gong, og ordi ein
// hev slege upp, finst framleis naar ordbøkene paa nettet ikkje svarar.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// utanMistenkte tek NAOB og Mållekken ut or svar fraa fyre utgaava 3. Dei
// kunde gjeva ein artikkel som berre hadde ordet i eit sitat, og svaret
// segjer ikkje kven av deim det gjeld. Ordet vert spurt um paa nytt.
func utanMistenkte(s Ordside) Ordside {
	if s.Utg < 3 {
		s.Kjelder = slices.DeleteFunc(s.Kjelder,
			func(k Ordkjelda) bool {
				return k.Kjelde == "naob" ||
					k.Kjelde == "maallekken"
			})
	}
	return s
}

// vantarSmaaord segjer um svaret er fraa fyrr smaaordi fekk ordklassa.
// Daa var «meg» berre verbet «mige», og det er betre aa spyrja paa nytt.
func vantarSmaaord(nykel string, s Ordside) bool {
	if s.Utg >= 4 {
		return false
	}
	slag, ord, _ := strings.Cut(nykel, "|")
	r := vanlegRekkja(slag, ord)
	return len(r) > 0 && !slices.Contains([]string{"namnord",
		"gjerningord", "kjenneord", "biord"}, r[0])
}

// misstBokstav segjer um svaret kann vera um eit anna ord: fyre utgaava 5
// kasta ei av ordbøkene ò, ó og ô, so «òg» var bokstaven G.
func misstBokstav(nykel string, s Ordside) bool {
	return s.Utg < 5 && !strings.HasPrefix(nykel, "non|") &&
		strings.ContainsAny(nykel, "òóôÒÓÔ")
}

type uppslagsminne struct {
	sync.Mutex
	sti   string
	ord   map[string]Ordside
	skitt bool
	utg   int // aukar for kvart nytt svar
}

func lesMinne(mappe string) *uppslagsminne {
	m := &uppslagsminne{
		sti: filepath.Join(mappe, "uppslag.json"),
		ord: map[string]Ordside{},
	}
	raatt, err := os.ReadFile(m.sti)
	if err == nil {
		if err := json.Unmarshal(raatt, &m.ord); err != nil {
			log.Printf("uppslag: %v", err)
		}
	}
	for nykel, s := range m.ord {
		if vantarSmaaord(nykel, s) || misstBokstav(nykel, s) {
			delete(m.ord, nykel)
			continue
		}
		m.ord[nykel] = utanMistenkte(s)
	}
	go m.skrivJamt()
	return m
}

func (m *uppslagsminne) hent(nykel string) (Ordside, bool) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.ord[nykel]
	return s, ok
}

// legg tek vare paa eit svar. Ein feil vert ikkje gøymd: neste gong
// spør me ordbøkene att.
func (m *uppslagsminne) legg(nykel string, s Ordside) {
	if s.Feil != "" {
		return
	}
	m.Lock()
	m.ord[nykel] = s
	m.skitt = true
	m.utg++
	m.Unlock()
}

func (m *uppslagsminne) utgaava() int {
	m.Lock()
	defer m.Unlock()
	return m.utg
}

// skrivJamt skriv fila naar noko er nytt, høgst eingong i sekundet.
func (m *uppslagsminne) skrivJamt() {
	for range time.Tick(time.Second) {
		m.Lock()
		if !m.skitt {
			m.Unlock()
			continue
		}
		raatt, err := json.Marshal(m.ord)
		m.skitt = false
		m.Unlock()
		if err == nil {
			err = writeAtomic(m.sti, raatt)
		}
		if err != nil {
			log.Printf("uppslag: %v", err)
		}
	}
}

func writeAtomic(sti string, raatt []byte) error {
	if err := os.MkdirAll(filepath.Dir(sti), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(sti+".tmp", raatt, 0o644); err != nil {
		return err
	}
	return os.Rename(sti+".tmp", sti)
}
