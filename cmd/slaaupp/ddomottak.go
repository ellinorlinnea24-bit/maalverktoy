package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"aasen/internal/grunn"
)

// Mottaket er svaret paa at ordnet.dk ikkje vil snakka med oss.
//
// Den Danske Ordbog svarar 401 til alt som ikkje er ein nettlesar, so
// «Oprindelse» — det einaste stadet dansk etymologi finst — er utanfor
// rekkjevidd for eit program. Sidone kann berre lesast av ein lesar som
// alt hev løyst utfordringi deira.
//
// Men verktøyet *er* ein lesar. Difor snur me det: i staden for at
// slaaupp gjeng ut paa netet, kjem sidone inn. Ein liten tenar tek imot
// dei og legg deim i buffermappa der dansk.go alt leitar etter deim.
//
//	slaaupp -ddo-mottak :8123
//
// So opnar ein ordnet.dk i nettlesaren og limer inn snutten tenaren
// skriv ut. Han hentar sidone med lesaren sine eigne kakor — same
// upphav, so dei fylgja med av seg sjølve — og sender deim hit.
//
// Ingi kake gjeng ut or lesaren, og ingen ting gjeng gjenom ein tridje
// part. Sidone du alt hev lov til aa lesa, vert lagra der du kann lesa
// deim att.
const ddoMottakSnutt = `(async () => {
  const ord = %s;
  const mottak = %q;
  let gjort = 0, sviktad = [];
  for (const o of ord) {
    try {
      const r = await fetch("/ddo/ordbog?query=" + encodeURIComponent(o),
                            {credentials: "include"});
      // 202 er bot-utfordringi deira. Kjem ho, spurde me for tett, og
      // daa skal me stogga — ikkje halda fram og lagra tomme sidor.
      if (r.status === 202) {
        console.warn("ordnet.dk utfordrar (202) — stoggar ved «" + o +
                     "». Lat sida liggja ei stund og prøv resten sidan.");
        break;
      }
      if (!r.ok) { sviktad.push(o + " (" + r.status + ")"); continue; }
      const d = new DOMParser().parseFromString(await r.text(), "text/html");
      const art = d.querySelector("article");
      const t = art ? (art.innerText || art.textContent || "") : "";
      if (!/OPRINDELSE/i.test(t)) { sviktad.push(o + " (inkje Oprindelse)"); continue; }
      await fetch(mottak + "/ddo/" + encodeURIComponent(o),
                  {method: "POST", body: t});
      gjort++;
      await new Promise(s => setTimeout(s, 900));
    } catch (e) { sviktad.push(o + " (" + e + ")"); }
  }
  console.log("lagra " + gjort + " av " + ord.length +
              (sviktad.length ? " — sveik: " + sviktad.join(", ") : ""));
})()`

// ddoMottak lyder etter sidor fraa nettlesaren og legg deim i bufferen.
//
// Med ein grunnstig (-grunn) ligg mottaket under han, og snutten sender
// dit. Stigen «/ddo/ordbog» i sjølve snutten er ordnet.dk sin, og
// fylgjer ikkje grunnen.
func ddoMottak(adr, grunnSti string) error {
	mux := http.NewServeMux()

	// Lesaren spør fyrst um lov (preflight), av di me sender ein POST
	// fraa ordnet.dk til denne maskini.
	lov := func(w http.ResponseWriter) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "*")
	}

	mux.HandleFunc("/ddo/", func(w http.ResponseWriter, r *http.Request) {
		lov(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "berre POST", http.StatusMethodNotAllowed)
			return
		}
		ord := strings.TrimPrefix(r.URL.Path, "/ddo/")
		if ord == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		kropp, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil || len(kropp) == 0 {
			http.Error(w, "tom kropp", http.StatusBadRequest)
			return
		}
		// Ei side utan «Oprindelse» skal ikkje lagrast.
		//
		// ordnet.dk byrjar aa svara 202 med ei utfordring naar ein spør
		// for tett, og daa fær lesaren ei tom eller framand side i
		// staden for artikkelen. Skreiv me henne til bufferen, vilde
		// verktøyet tru at ordet var henta og aldri spyrja meir — og
		// «dag» stod att med etymologien til «dag til dag-». Ein tom
		// buffer er betre enn ein gal.
		if !strings.Contains(strings.ToLower(string(kropp)), "oprindelse") {
			fmt.Fprintf(os.Stderr, "  %s  %s\n", raud("○"), ord+dim("  — inkje «Oprindelse» i sida; ikkje lagra"))
			http.Error(w, "inkje Oprindelse", http.StatusUnprocessableEntity)
			return
		}
		stig, err := bufferFil(ddoSidemappe, ord)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		osSkriv(stig, kropp)
		fmt.Fprintf(os.Stderr, "  %s  %-14s %s\n", gronn("●"), ord, dim(avkort(ddoUpphav(ord), 90)))
		fmt.Fprintln(w, "ok")
	})

	// Adressa kann vera «:8123» eller «127.0.0.1:8123»; utan vert er
	// det localhost.
	vert := "localhost" + adr
	if !strings.HasPrefix(adr, ":") {
		vert = adr
	}
	mottak := "http://" + vert + grunnSti
	fmt.Printf("slaaupp tek imot DDO-sidor paa %s\n\n", mottak)
	fmt.Println("  1. Opna https://ordnet.dk/ddo/ordbog?query=bog i nettlesaren")
	fmt.Println("  2. Opna konsollen (F12) og lim inn:")
	fmt.Println()
	fmt.Println(ddoSnuttFor(ddoStandardord, mottak))
	fmt.Println()
	fmt.Println("  Byt ut ordlista med dine eigne ord.")
	fmt.Println()

	return http.ListenAndServe(adr, grunn.Handler(grunnSti, mux))
}

// ddoSnuttFor byggjer snutten med ei ordliste i.
func ddoSnuttFor(ord []string, mottak string) string {
	var b strings.Builder
	b.WriteString("[")
	for i, o := range ord {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%q", o)
	}
	b.WriteString("]")
	return fmt.Sprintf(ddoMottakSnutt, b.String(), mottak)
}

// ddoStandardord er dei ordi snutten hentar naar ein ikkje segjer noko
// anna: dei orda samanlikningi oftast fell paa.
var ddoStandardord = []string{"bog", "hus", "tid", "sol", "bord", "bok"}
