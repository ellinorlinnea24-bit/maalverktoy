// Leseplassen: prosenten fylgjer rullingi, staden vert lagra hjaa
// tenaren, og innhaldslista fell ned fraa namnet paa boki.
//
// I ei open bok rullar alt med sida. Berre Grammatikken hev ei stong som
// fylgjer med, og daa tel alt nedanfor henne.
//
// Medan ein rullar, vert berre eitt maal lese (arket) og eitt sett
// (lengdi paa lina). Staden vert funnen fyrst naar ein stoggar, og berre
// naar lesaren sjølv hev rulla: ei side som berre er opna, segjer ikkje at
// ein las der, og skal ikkje gjelda framum det telefonen saag sidan.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";

  var KVIL = 900;    // ms etter siste rulling fyrr staden vert lagra
  var bok, del, fyre, ord, alt, sist, timar;
  var rulla = 0;     // naar lesaren sist rulla delen; 0 er aldri

  function linja() { return document.getElementById("linja"); }
  function arket() {
    return document.querySelector("#innhald .bolk, .stykkeark[data-del]");
  }
  var volume = document.querySelector(".volume");
  function bar() { return document.querySelector(".bokstong"); }
  function barHeight() { return bar() ? bar().offsetHeight : 0; }
  // stong er kvar stonga endar no; ho kann vera burte.
  function stong() {
    return bar() ? Math.max(0, bar().getBoundingClientRect().bottom) : 0;
  }

  // les tek boki og delen or stonga; htmx byter henne i Grammatikken.
  function les() {
    var l = linja();
    clearTimeout(timar);
    rulla = 0;
    jumping = Date.now() + 600; // htmx rullar til toppen
    bok = null;
    if (!l || !arket() || +l.dataset.del < 0) return;
    bok = l.dataset.bok;
    del = +l.dataset.del;
    fyre = +l.dataset.before;
    ord = +l.dataset.part;
    alt = +l.dataset.all || 1;
    sist = "";
    teikn();
  }

  // brok er kor mykje av arket som er lese: 0 naar toppen syner, 1 naar
  // botnen gjer det. Høgdi paa stonga tel same um ho er framme eller
  // ikkje, so talet stend still naar ho kjem og gjeng.
  function brok() {
    var r = arket().getBoundingClientRect(), t = barHeight();
    var veg = r.height - (innerHeight - t);
    if (veg <= 0) return 1;
    return Math.max(0, Math.min(1, (t - r.top) / veg));
  }

  function riftOpen() { return !!window.Rift && Rift.open(); }

  function teikn() {
    if (!bok || riftOpen()) return;
    var p = 100 * (fyre + ord * brok()) / alt;
    var rail = document.querySelector(".rail i");
    if (rail) rail.style.width = p.toFixed(2) + "%";
    var t = Math.round(p) + " %";
    [document.getElementById("prosent"),
      document.querySelector(".contents [aria-current=page] .merk")]
      .forEach(function (e) {
        if (e && e.textContent !== t) e.textContent = t;
      });
  }

  // blokkene er borni av arket, utan remsa til ei note (notes.js).
  function blokkene() {
    return arket().querySelectorAll(":scope > :not(.note-strip)");
  }

  // fyrsteSynt er nummeret paa den fyrste blokka med ei heil line under
  // stonga. Blokkene stend i rekkja, so ein kann halvera seg fram.
  function fyrsteSynt(blokker) {
    var grense = stong() +
      (parseFloat(getComputedStyle(arket()).lineHeight) || 30);
    var a = 0, b = blokker.length - 1;
    while (a < b) {
      var m = (a + b) >> 1;
      if (blokker[m].getBoundingClientRect().bottom > grense) b = m;
      else a = m + 1;
    }
    return a;
  }

  // nummeret ein er ved, slik boki sjølv tel: prenta side, paragraf
  // eller strofe. 0 naar boki ikkje tel.
  function nummer(blokker, i) {
    var sider = arket().querySelectorAll(".sidetal");
    if (sider.length) {
      var t = stong() + 40, nr = +sider[0].dataset.side - 1;
      for (var j = 0; j < sider.length; j++) {
        if (sider[j].getBoundingClientRect().top > t && j) break;
        nr = +sider[j].dataset.side;
      }
      return nr;
    }
    for (; i >= 0; i--) {
      var m = /^[ps](\d+)$/.exec(blokker[i].id);
      if (m) return +m[1];
    }
    return 0;
  }

  function staden() {
    var b = brok();
    var blokker = blokkene(), i = fyrsteSynt(blokker);
    return new URLSearchParams({ bok: bok, del: del, brok: b.toFixed(4),
      merke: b === 0 ? "" : blokker[i].id || "b" + i,
      blokk: blokker[i].dataset.b || blokker[i].id,
      nr: nummer(blokker, i) });
  }

  // lagra sender staden, um han er ein annan enn sist. Naar sida vert
  // gøymd, lyt nettlesaren taka seg av sendingi sjølv.
  function lagra(gøymd) {
    clearTimeout(timar);
    if (!bok || !rulla || riftOpen()) return;
    var s = staden(), t = s.toString();
    if (t === sist) return;
    sist = t;
    // Klokka aat tenaren gjeld, so han fær kor lenge det er sidan.
    var ago = Math.max(0, Date.now() - rulla);
    s.set("ago", ago);
    if (!navigator.onLine) {
      seinare(s, ago);
    } else if (gøymd === true && navigator.sendBeacon) {
      navigator.sendBeacon(GRUNN + "/leseplass", s);
    } else {
      fetch(GRUNN + "/leseplass", { method: "POST", body: s })
        .then(function (r) { if (r.status === 401) throw new Error(401); })
        .catch(function () { seinare(s, ago); });
    }
  }

  // seinare legg staden i utboksen; tenaren fær honom naar nettet er
  // attende (offline.js).
  function seinare(s, ago) {
    Fraakopla.hending({ type: "place", book: bok, part: "a" + (del + 1),
      block: s.get("blokk"), frac: +s.get("brok"), n: +s.get("nr") }, ago);
  }

  // eigi segjer um det er lesaren som rullar, og ikkje eit skript.
  function eigi() {
    return touched && Date.now() >= jumping && !riftMoves();
  }

  var ventar = false;
  addEventListener("scroll", function () {
    if (!bok) return;
    if (eigi() && !riftOpen()) {
      rulla = Date.now();
      clearTimeout(timar);
      timar = setTimeout(lagra, KVIL);
    }
    if (ventar) return;
    ventar = true;
    requestAnimationFrame(function () { ventar = false; teikn(); });
  }, { passive: true });
  addEventListener("resize", teikn);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden" && rulla) lagra(true);
  });

  // ---- Stonga gjeng undan --------------------------------------------
  // Rullar ein nedyver, gjeng stonga upp or vindauget, og ho kjem att
  // naar ein rullar uppyver, er øvst paa sida eller tek i henne med
  // tastaturet. Berre det lesaren sjølv rullar, tel: skript som flyttar
  // sida, sender «jump» fyrst, og daa stend stonga som ho stod.
  var DOWN = 24, UP = 12; // pikslar i same leidi fyrr noko hender
  var from = scrollY, at = scrollY, touched = false, jumping = 0;

  function show() { if (bar()) bar().classList.remove("away"); }

  function slide() {
    var end = document.documentElement.scrollHeight - innerHeight;
    // Safari let sida sprette utyver endane; det er ikkje rulling.
    var y = Math.max(0, Math.min(end, scrollY));
    if (!eigi()) {
      from = at = y;
      return;
    }
    if ((y > at) !== (at > from)) from = at; // ein snudde
    at = y;
    if (y < bar().offsetHeight || from - y > UP) show();
    else if (y - from > DOWN && !open() && !bar().matches(
      ":has(:focus-visible)")) bar().classList.add("away");
  }

  function riftMoves() { return !!document.querySelector(".rift:not(.open)"); }

  ["wheel", "touchstart", "keydown", "pointerdown"].forEach(function (n) {
    addEventListener(n, function () { touched = true; },
      { passive: true, capture: true });
  });
  if (bar()) addEventListener("scroll", slide, { passive: true });
  document.addEventListener("jump", function () {
    jumping = Date.now() + 600;
  });
  // Tabulatoren kann gaa til stonga. Er ho ikkje framme med ein gong,
  // rullar nettlesaren sida for aa finna knappen.
  document.addEventListener("keydown", function (e) {
    var b = bar();
    if (e.key !== "Tab" || !b || !b.classList.contains("away")) return;
    b.style.transition = "none";
    show();
    void b.offsetHeight;
    b.style.transition = "";
  }, true);
  document.addEventListener("htmx:afterSettle", show);

  // Stilarket kann ikkje vita kor høg stonga er: ho kjem av namnet paa
  // delen, av skrifti lesaren vel, og av kor mange linor knappane i
  // Grammatikken tek. Alt som skal liggja klårt av henne, reknar fraa
  // --toppline, so ho vert maald fyrr noko hoppar. I ei open bok er det
  // same med det som stend i margen: arket lyt vita kor høgt det er.
  function measure() {
    document.documentElement.style.setProperty("--toppline",
      barHeight() + "px");
    if (!volume) return;
    [["--head", ".running summary"], ["--foot", ".folio"]]
      .forEach(function (p) {
        var e = volume.querySelector(p[1]);
        if (e) volume.style.setProperty(p[0], e.offsetHeight + "px");
      });
  }
  measure();
  var measured = document.querySelectorAll(
    ".bokstong, .volume > .running, .volume > .folio");
  if (window.ResizeObserver) {
    var watcher = new ResizeObserver(measure);
    measured.forEach(function (e) { watcher.observe(e); });
  } else {
    addEventListener("resize", measure);
  }

  // ---- Attende til staden --------------------------------------------
  // Ei blokk heiter id-en sin («a3.b17»), og stundom hev ho eit anna
  // anker attaat. Eldre bokmerke hev «b» og nummeret i arket.
  function attende() {
    var h = location.hash.slice(1), m = /^b(\d+)$/.exec(h);
    var e = m ? arket() && blokkene()[+m[1]]
      : /^a\d+\.b\d+$/.test(h) &&
        document.querySelector('[id="' + h + '"],[data-b="' + h + '"]');
    if (e) {
      jumping = Date.now() + 600;
      e.scrollIntoView({ block: "start" });
    }
    return !!e;
  }
  if (attende() && document.fonts) {
    // Skrifti kann koma etterpaa og flytta teksten.
    document.fonts.ready.then(function () { if (!riftOpen()) attende(); });
  }

  // ---- Innhaldslista -------------------------------------------------
  // <details> opnar og let att sjølv. Her er det som gjer henne til ei
  // luke: ho fyller rommet under ryggen, syner staden ein er paa, og vert
  // att naar ein trykkjer attmed, gjeng ut or henne eller trykkjer Escape.
  function open() { return document.querySelector(".spine[open]"); }
  function latAtt() {
    var o = open();
    if (o) o.open = false;
    return o;
  }

  function maalRommet() {
    var o = open(), c = o && o.querySelector(".contents");
    if (!c) return;
    c.style.setProperty("--room", Math.max(160,
      innerHeight - c.getBoundingClientRect().top - 12) + "px");
  }

  // toggle bobler ikkje, og ryggen vert bytt ut i Grammatikken.
  document.addEventListener("toggle", function (e) {
    if (!e.target.matches(".spine") || !e.target.open) return;
    maalRommet();
    var c = e.target.querySelector(".contents");
    var no = c.querySelector("[aria-current=page]");
    if (!no) return;
    c.scrollTop += no.getBoundingClientRect().top -
      c.getBoundingClientRect().top - c.clientHeight / 3;
  }, true);
  addEventListener("resize", maalRommet);

  // Eit trykk i teksten medan lista er open, let henne berre att; ordet
  // under fingeren vert ikkje slege upp.
  document.addEventListener("click", function (e) {
    var o = open();
    if (!o || o.contains(e.target)) return;
    o.open = false;
    if (e.target.closest("a, button, input, label")) return;
    e.preventDefault();
    e.stopPropagation();
  }, true);
  document.addEventListener("keydown", function (e) {
    var o = e.key === "Escape" && latAtt();
    if (!o) return;
    e.stopPropagation(); // rifta under vert ståande
    o.querySelector("summary").focus();
  }, true);
  document.addEventListener("focusout", function (e) {
    var o = open();
    if (o && e.relatedTarget && o.contains(e.target) &&
        !o.contains(e.relatedTarget)) o.open = false;
  });
  // Kjem ein attende til sida, stend lista att.
  addEventListener("pagehide", latAtt);
  document.addEventListener("htmx:beforeHistorySave", latAtt);

  document.addEventListener("htmx:afterSettle", les);
  document.addEventListener("htmx:historyRestore", les);
  les();
})();
