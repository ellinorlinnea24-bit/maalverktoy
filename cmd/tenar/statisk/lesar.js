// Lesarval og småting som ikkje treng tenaren: skriftform, skriftval,
// drakt, hopp til paragraf, og utheving i tavlene.
(function () {
  "use strict";

  var rot = document.documentElement;
  var LAGER = "aasen-lesar";

  // Grunnstigen bak framdøra (tenar -grunn), t.d. «/bibliotek»; tom
  // naar tenaren stend aaleine. Alle adresser i JS gjeng gjenom veg.
  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  function veg(sti) { return GRUNN + sti; }

  var val = {
    skrift: "maguntia",
    ui: "antiqua",
    ligatur: "trykk",
    storleik: "vanleg",
    tema: matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"
  };
  try {
    var lagra = JSON.parse(localStorage.getItem(LAGER) || "{}");
    Object.keys(val).forEach(function (k) {
      if (lagra[k] !== undefined && lagra[k] !== null) val[k] = lagra[k];
    });
  } catch (e) { /* utan lager går det fint òg */ }

  function lagre() {
    try { localStorage.setItem(LAGER, JSON.stringify(val)); } catch (e) {}
  }

  // ---- Skriftform: fraktur med lang ſ, eller antikva med rund s ------
  // Lang ſ er ei reint visuell form av same bokstav, so antikva-visinga
  // byter henne ut. Originalen blir teken vare på, so ein kan gå att
  // utan å hente teksten på nytt.
  // Teksten i arket blir samla om att for kvar ny del; ſ-en i apparatet -
  // «Grenſeſnitt», Om-luka, ryggen - berre ein gong.
  //
  // Dei maa haldast frå kvarandre. Eit sveip over heile body for kvart
  // delbyte var ikkje idempotent: stod visinga i antikva, hadde
  // apparatnodane alt fenge rund s, «ſ» fanst ikkje i dei lenger, og dei
  // fall ut av lista for godt. Gjekk ein so attende til fraktur, kom arket
  // att - det var nyhenta frå tenaren - medan menyane stod med rund s til
  // sida vart lasta om.
  var nodar = [];
  var apparatnodar = [];

  function finn(rotnode) {
    var ut = [];
    if (!rotnode) return ut;
    var gaa = document.createTreeWalker(rotnode, NodeFilter.SHOW_TEXT, null);
    var n;
    while ((n = gaa.nextNode())) {
      if (n.nodeValue.indexOf("ſ") !== -1) {
        ut.push({ node: n, trykk: n.nodeValue, antikva: n.nodeValue.replace(/ſ/g, "s") });
      }
    }
    return ut;
  }

  // Antikva er eit skriftval jamsides frakturane. Er han vald, gaar
  // teksten over til latinske bokstavar med rund s.
  function erFraktur() { return val.skrift !== "antiqua"; }

  function byt(liste, fraktur) {
    for (var i = 0; i < liste.length; i++) {
      liste[i].node.nodeValue = fraktur ? liste[i].trykk : liste[i].antikva;
    }
  }

  function settSkriftform() {
    var fraktur = erFraktur();
    byt(nodar, fraktur);
    byt(apparatnodar, fraktur);
    var meme = document.getElementById("meme");
    if (meme) {
      if (fraktur) { meme.setAttribute("hidden", ""); } else { meme.removeAttribute("hidden"); }
    }
  }

  function settVising() {
    rot.setAttribute("data-skrift", val.skrift);
    rot.setAttribute("data-ui", val.ui);
    rot.setAttribute("data-ligatur", val.ligatur);
    rot.setAttribute("data-storleik", val.storleik);
    rot.setAttribute("data-theme", val.tema);
    [["skrift", val.skrift], ["ui", val.ui], ["ligatur", val.ligatur],
     ["storleik", val.storleik], ["tema", val.tema]]
      .forEach(function (par) {
        var knappar = document.querySelectorAll("[data-" + par[0] + "]");
        for (var i = 0; i < knappar.length; i++) {
          knappar[i].setAttribute("aria-pressed",
            String(knappar[i].getAttribute("data-" + par[0]) === par[1]));
        }
      });
  }

  (function samleFyrst() {
    var innhald = document.getElementById("innhald");
    finn(document.body).forEach(function (r) {
      if (innhald && innhald.contains(r.node)) { nodar.push(r); }
      else { apparatnodar.push(r); }
    });
  })();
  settSkriftform();
  settVising();

  // ---- Lukene under topplinja ----------------------------------------
  // Berre éi om gongen; opnar ein den eine, lukkar den andre seg.
  var stilling = document.getElementById("stilling");
  var luker = [
    { luke: stilling, knapp: document.getElementById("opnastilling") },
    { luke: document.getElementById("stutt"), knapp: document.getElementById("opnastutt") },
    { luke: document.getElementById("om"), knapp: document.getElementById("opnaom") }
  ];

  // ---- Rifta ----------------------------------------------------------
  // Aa opne ei luke er aa rive arket tvers over: sjaa rift.js. Luka vert
  // flytt inn i opninga og attende heim naar rifta er att.
  // heim er der lukene bur naar dei er att.
  var heim = document.querySelector(".lesefelt");
  var stong = document.querySelector(".topp");

  function toppline() {
    return stong ? stong.getBoundingClientRect().bottom : 0;
  }

  // landing er der eit hopp landar: klar av linja, med litt luft (same
  // som --landing i stilarket). Ho vart kalla av nesteParagraf, men
  // fanst ikkje, so «Hopp» med tomt felt kasta ein feil.
  function landing() {
    return toppline() + 1.5 * parseFloat(getComputedStyle(rot).fontSize);
  }

  // Stilarket kan ikkje vite kor høg den faste linja er: ho kjem av
  // innhaldet sitt, ho fylgjer skrifta lesaren vel i grensesnittet, og
  // knapperekkja bryt seg i to paa smal skjerm - maalt frå 61 til 104 px
  // mot dei 63 stilarket gissa paa. Alt som skal liggje klar av linja -
  // margen over arket, lufta rundt luka, avstanden eit hopp landar paa -
  // reknar frå --toppline, so vi maaler henne og skriv maalet attende inn.
  function maalStonga() {
    if (!stong) return;
    rot.style.setProperty("--toppline",
      stong.getBoundingClientRect().height + "px");
  }
  if (stong && window.ResizeObserver) {
    // Fyrer med ein gong ved observe, so det dekkjer fyrste maalinga òg.
    new ResizeObserver(maalStonga).observe(stong);
  } else {
    maalStonga();
    addEventListener("resize", maalStonga);
  }

  // Kvar luke hugsar kven ho stod framfor, so ho kjem attende dit. Vart
  // ho lagd bakarst i lesefeltet, hamna ho etter heile kapitlet i tabb-
  // og leserekkja; og la vi henne berre framfor teksten, bytte dei tre
  // menyane innbyrdes rekkjefylgje kvar gong ei av dei hadde vore open.
  luker.forEach(function (par) { par.attende = par.luke.nextSibling; });

  // Ei luke opnar seg der lesaren er: rifta skil teksten under lina
  // 40 % ned i leseflata, og luka ligg i opninga til ho er att.
  function opneLuke(par) {
    var r = window.Rift && Rift.opne({ punkt: true }, function (innhald) {
      par.luke.removeAttribute("hidden");
      innhald.appendChild(par.luke);
    }, {
      eigar: "luke",
      vedLukk: function () {
        par.luke.setAttribute("hidden", "");
        heim.insertBefore(par.luke, par.attende);
        merk(par, false);
        if (par.open === r) par.open = null;
      }
    });
    if (!r) return;
    par.open = r;
    merk(par, true);
  }

  function merk(par, open) {
    par.knapp.setAttribute("aria-expanded", String(open));
    par.knapp.setAttribute("aria-pressed", String(open));
  }

  luker.forEach(function (par) {
    par.knapp.addEventListener("click", function () {
      if (par.open) { Rift.lukk(); return; }
      opneLuke(par);
    });
  });

  // Escape lèt rifta att (sjaa rift.js); fokus gjeng attende til knappen.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") return;
    luker.forEach(function (par) { if (par.open) par.knapp.focus(); });
  }, true); // fyre rift.js, so luka framleis er open

  // Byter ein grad, skrift eller ligaturar, flyt heile satsen om. Utan eit
  // anker misser lesaren staden sin: rullestoda staar att paa same
  // pikselen medan teksten under han har flytt seg, og di lenger inne i
  // boka ein er, di lenger unna hamnar ein - paa «Stor» er satsen 14 %
  // høgare, so ved rull 9000 er ein over tusen pikslar frå der ein las.
  // Vi festar oss i den fyrste blokka som er synleg under stonga.
  function staden() {
    var grense = toppline();
    var blokker = document.querySelectorAll(".bolk > *");
    for (var i = 0; i < blokker.length; i++) {
      var r = blokker[i].getBoundingClientRect();
      if (r.bottom > grense) { return { el: blokker[i], y: r.top }; }
    }
    return null;
  }

  function attTil(stad) {
    if (!stad || !stad.el.isConnected) return;
    scrollBy(0, Math.round(stad.el.getBoundingClientRect().top - stad.y));
  }

  stilling.addEventListener("click", function (e) {
    var k = e.target.closest("button");
    if (!k) return;
    ["skrift", "ui", "ligatur", "storleik", "tema"].forEach(function (felt) {
      var v = k.getAttribute("data-" + felt);
      if (v) { val[felt] = v; }
    });
    var stad = staden();
    settVising();
    settSkriftform();
    lagre();
    attTil(stad);
  });

  // ---- Hopp til paragraf --------------------------------------------
  var form = document.getElementById("paragrafform");
  form.addEventListener("submit", function (e) {
    e.preventDefault();
    var nr = document.getElementById("paragrafnr").value.trim();
    if (nr) {
      window.location.href = veg("/paragraf/" + encodeURIComponent(nr));
      return;
    }
    nesteParagraf();
  });

  // Utan tal i feltet tek Hopp deg til neste paragraf nedanfor. Grensa er
  // der eit hopp landar - ikkje sjølve topplinja. Med linja som grense
  // stod Hopp fast: paragrafen han nett hadde hoppa til laag 88 px ned,
  // altso nedanfor linja si 68, so han fann han om att og blinka i staden
  // for aa gaa vidare.
  function nesteParagraf() {
    var under = landing() + 4;
    var alle = document.querySelectorAll(".paragraf");
    for (var i = 0; i < alle.length; i++) {
      if (alle[i].getBoundingClientRect().top > under) {
        history.replaceState(null, "", "#" + alle[i].id);
        blink(alle[i]);
        return;
      }
    }
  }

  // ---- Landing: ein glød der ein hoppar ------------------------------
  // Klassa maa av att naar gløden er utbrend. Vart ho staaande, laag ho
  // paa blokka for godt - og ein CSS-animasjon byrjar heilt paa nytt kvar
  // gong elementet blir sett inn i treet att, og rifta kopierer blokka
  // ho skil: utan dette slo gløden til i kopien kvar gong ei luke opna
  // seg.
  function blink(el) {
    if (!el) return;
    el.classList.remove("landa");
    void el.offsetWidth; // tvingar animasjonen til aa byrje paa nytt
    el.classList.add("landa");
    el.addEventListener("animationend", function av(e) {
      if (e.animationName !== "landing") return;
      el.classList.remove("landa");
      el.removeEventListener("animationend", av);
    });
    var still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollIntoView({ behavior: still ? "auto" : "smooth",
      block: "start" });
  }

  function merkIRegister(ankar) {
    var alle = document.querySelectorAll(".undertitlar a");
    for (var i = 0; i < alle.length; i++) {
      alle[i].setAttribute("aria-current", String(alle[i].getAttribute("data-hopp") === ankar));
    }
  }

  document.addEventListener("click", function (e) {
    var a = e.target.closest("a[data-hopp]");
    if (!a) return;
    e.preventDefault();
    var ankar = a.getAttribute("data-hopp");
    var mål = document.getElementById(ankar);
    if (!mål) return;
    history.replaceState(null, "", "#" + ankar);
    merkIRegister(ankar);
    blink(mål);
  });

  // Klikk paa eit §-nummer: lat blinken og avstanden til topplina gjelda
  // her òg, i staden for nettlesaren sitt raa hopp.
  document.addEventListener("click", function (e) {
    var a = e.target.closest(".paragraf .tal");
    if (!a) return;
    e.preventDefault();
    var id = a.getAttribute("href").slice(1);
    history.replaceState(null, "", "#" + id);
    blink(document.getElementById(id));
  });

  // Kom vi hit med ein #-adresse, hopp dit naar sida er ferdig.
  function blinkFråAdresse() {
    if (!location.hash) return;
    var el = document.getElementById(location.hash.slice(1));
    if (el) { setTimeout(function () { blink(el); }, 60); }
  }
  blinkFråAdresse();

  // ---- Tavler: rad og kolonne under peikaren ------------------------
  function kolonneAv(td) {
    return Array.prototype.indexOf.call(td.parentNode.children, td);
  }

  function settKolonne(tabell, n, klasse) {
    var rader = tabell.rows;
    for (var i = 0; i < rader.length; i++) {
      for (var j = 0; j < rader[i].cells.length; j++) {
        rader[i].cells[j].classList.toggle(klasse, j === n && n >= 0);
      }
    }
  }

  document.addEventListener("mouseover", function (e) {
    var td = e.target.closest(".oppsett td");
    if (!td) return;
    settKolonne(td.closest("table"), kolonneAv(td), "kolonne");
  });

  document.addEventListener("mouseout", function (e) {
    var td = e.target.closest(".oppsett td");
    if (!td) return;
    settKolonne(td.closest("table"), -1, "kolonne");
  });

  document.addEventListener("click", function (e) {
    var td = e.target.closest(".oppsett td");
    if (!td) return;
    var tabell = td.closest("table");
    var rad = td.parentNode;
    var alt = tabell.querySelectorAll("tr.merkt");
    var alt2 = tabell.querySelectorAll("td.kolonne-merkt");
    var stodMerkt = rad.classList.contains("merkt") && td.classList.contains("kolonne-merkt");
    for (var i = 0; i < alt.length; i++) { alt[i].classList.remove("merkt"); }
    for (var j = 0; j < alt2.length; j++) { alt2[j].classList.remove("kolonne-merkt"); }
    if (!stodMerkt) {
      rad.classList.add("merkt");
      settKolonne(tabell, kolonneAv(td), "kolonne-merkt");
    }
  });


  // ---- Ny del henta inn ---------------------------------------------
  document.body.addEventListener("htmx:afterSwap", function (e) {
    if (!e.target || e.target.id !== "innhald") return;
    nodar = finn(e.target);
    settSkriftform();
    // Ein ny bolk er henta, og han skal byrje paa toppen. Utan dette
    // vart rullinga staaande der ho var, og eit ankar frå den førre
    // bolken kunne dra oss ned att.
    history.replaceState(null, "", location.pathname);
    scrollTo({ top: 0, behavior: "auto" });
    // Ryggskiltet staar utanfor #registerliste, som er det htmx byter ut,
    // so det maa merkjast her. Elles vart det staaande som aktivt etter
    // at ein hadde forlate tittelbladet.
    var skilt = document.querySelector(".register-topp");
    if (skilt) {
      skilt.classList.toggle("aktiv", location.pathname === veg("/del/0"));
    }
  });

  document.body.addEventListener("htmx:afterOnLoad", function (e) {
    var lenke = e.detail && e.detail.elt;
    if (!lenke || !lenke.closest) return;
    var li = lenke.closest("li");
    if (!li) return;
    var gamle = document.querySelector(".register li.aktiv");
    if (gamle) gamle.classList.remove("aktiv");
    li.classList.add("aktiv");
  });
})();
