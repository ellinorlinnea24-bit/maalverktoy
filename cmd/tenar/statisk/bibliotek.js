// Trykk paa eit ord: uppslag. Trykk paa eit namn: rollekort. Fraa
// uppslaget: eit kort av ordet eller av replikken.
//
// Gjeld i grammatikken (#innhald .bolk) og i Ibsen-stykka
// (.stykkeark). Svaret opnar seg i ei rift under lina (rift.js). Ordet
// som er trykt, vert merkt gult medan rifta er open, med CSS Custom
// Highlight naar nettlesaren kann det.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  function veg(sti) { return GRUNN + sti; }

  var stykke = document.querySelector(".stykkeark");
  var BOK = stykke ? stykke.dataset.bok : "grammatik";

  // ---- Rifta --------------------------------------------------------
  var innhald = null; // innhaldet i rifta som er open no
  var merkt = null; // knappen som er merkt medan rifta er open
  var tal = 0; // kvart uppslag fær eit nummer; gamle svar vert kasta

  function rydd() {
    innhald = null;
    tal++;
    if (window.CSS && CSS.highlights) CSS.highlights.delete("trykt");
    if (merkt) { merkt.classList.remove("trykt"); merkt = null; }
  }

  // opna gjev rifta, eller null naar ingen stad finst aa opne henne.
  function opna(anker, html) {
    var r = window.Rift && Rift.opne(anker, function (inn) {
      inn.innerHTML = html;
    }, { eigar: "ord", vedLukk: rydd });
    if (!r) return null;
    innhald = r.innhald;
    innhald.setAttribute("role", "dialog");
    return r;
  }

  function ope() { return !!innhald && Rift.eigar() === "ord"; }
  function latAtt() { if (ope()) Rift.lukk(); }

  function esc(s) {
    return s.replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  // Svar som alt er henta i denne sida, og dei som er paa veg. Same
  // ordet andre gongen kjem utan nettrunde; eit ord som er paa veg
  // fraa pointerdown, vert ikkje spurt um att ved klikket.
  var henta = new Map();

  function tekstAv(adr) {
    if (henta.has(adr)) return henta.get(adr);
    var p = fetch(adr).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.text();
    });
    henta.set(adr, p);
    p.catch(function () { henta.delete(adr); });
    return p;
  }

  function hent(adr, maal, nr) {
    tekstAv(adr).then(function (html) {
      if (nr === tal) maal.innerHTML = html;
    }).catch(function () {
      if (nr === tal) maal.innerHTML = '<p class="feil">–</p>';
    });
  }

  // Ventemerket: tri linor som lyser opp etter kvarandre, so ein ser
  // med ein gong at uppslaget er i gang.
  var VENTAR = '<div class="ventar" aria-busy="true">' +
    "<span></span><span></span><span></span></div>";

  function ordAdr(ord) {
    return veg("/ord?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(BOK));
  }

  // ---- Ordet under fingeren -----------------------------------------
  var BOKSTAV = /[\p{L}\p{M}ſ]/u;

  function caret(x, y) {
    if (document.caretPositionFromPoint) {
      var p = document.caretPositionFromPoint(x, y);
      return p && { node: p.offsetNode, off: p.offset };
    }
    if (document.caretRangeFromPoint) {
      var r = document.caretRangeFromPoint(x, y);
      return r && { node: r.startContainer, off: r.startOffset };
    }
    return null;
  }

  function ordVed(x, y) {
    var c = caret(x, y);
    if (!c || !c.node || c.node.nodeType !== 3) return null;
    var t = c.node.data, a = c.off, b = c.off;
    var bindestrek = function (i) {
      return (t[i] === "-" || t[i] === "’" || t[i] === "'") &&
        BOKSTAV.test(t[i - 1] || "") && BOKSTAV.test(t[i + 1] || "");
    };
    while (a > 0 && (BOKSTAV.test(t[a - 1]) || bindestrek(a - 1))) a--;
    while (b < t.length && (BOKSTAV.test(t[b]) || bindestrek(b))) b++;
    if (a === b) return null;
    var range = document.createRange();
    range.setStart(c.node, a);
    range.setEnd(c.node, b);
    // Caret-API-et gjev næraste ord sjølv i margen; fingeren skal
    // vera paa ordet.
    var rr = range.getBoundingClientRect();
    if (x < rr.left - 4 || x > rr.right + 4 ||
        y < rr.top - 4 || y > rr.bottom + 4) return null;
    return { ord: t.slice(a, b), range: range };
  }

  // setningAv gjev setningi ordet stend i, i grammatikken.
  function setningAv(blokk, range) {
    var fyre = document.createRange();
    fyre.setStart(blokk, 0);
    fyre.setEnd(range.startContainer, range.startOffset);
    var heil = blokk.textContent.replace(/\s+/g, " ");
    var pos = fyre.toString().replace(/\s+/g, " ").length;
    var start = 0, slutt = heil.length;
    var re = /[.!?;:]\s/g, m;
    while ((m = re.exec(heil))) {
      if (m.index < pos) start = m.index + 2;
      else { slutt = m.index + 1; break; }
    }
    var s = heil.slice(start, slutt).trim();
    if (s.length > 320) s = s.slice(Math.max(0, pos - start - 150))
      .slice(0, 300).trim();
    return s;
  }

  // ---- Kort ---------------------------------------------------------
  function lagKort(knapp, data) {
    var skjema = new URLSearchParams(data);
    knapp.disabled = true;
    fetch(veg("/kort"), { method: "POST", body: skjema })
      .then(function (r) {
        if (!r.ok) throw new Error(r.status);
        return r.json();
      }).then(function (j) {
        knapp.classList.add("lagra");
        knapp.textContent = "✓ " + knapp.textContent;
        var f = document.querySelector(".kortlenkje .forfalne");
        if (j.forfalne && !f) {
          var l = document.querySelector(".kortlenkje");
          if (l) {
            f = document.createElement("span");
            f.className = "forfalne";
            l.appendChild(document.createTextNode(" "));
            l.appendChild(f);
          }
        }
        if (f) f.textContent = j.forfalne;
      }).catch(function () { knapp.disabled = false; });
  }

  // ---- Trykk --------------------------------------------------------
  function tekstflate(el) {
    if (el.closest(".rift")) return null;
    if (stykke) return el.closest(".stykkeark .tekst");
    var p = el.closest("#innhald .bolk p");
    return p && !el.closest(".oppsett") ? p : null;
  }

  function trykkOrd(e, flate, funne) {
    var nr = 0, del = 0, tekst;
    var replikk = flate.closest(".replikk");
    if (stykke) {
      del = parseInt(stykke.dataset.del || "0", 10);
      if (replikk) nr = parseInt(replikk.dataset.nr, 10);
      // Ein replikk er heil; i ei bok er setningi nok.
      tekst = replikk ? flate.textContent.replace(/\s+/g, " ").trim()
        : setningAv(flate, funne.range);
    } else {
      var bolk = flate.closest(".bolk");
      del = parseInt(bolk ? bolk.dataset.del : "0", 10);
      tekst = setningAv(flate, funne.range);
    }
    var ord = funne.ord;
    var r = opna({ range: funne.range },
      '<header class="flak-hovud"><span class="flak-ord">' + esc(ord) +
      "</span></header>" +
      '<div class="flak-svar">' + VENTAR + "</div>" +
      '<div class="flak-knappar">' +
      '<button type="button" data-kort="ord">Lag kort</button>' +
      (nr ? '<button type="button" data-kort="replikk">' +
        "Kort av replikken</button>" : "") +
      "</div>");
    if (!r) return;
    var nummer = ++tal;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
    var data = { bok: BOK, del: del, nr: nr, ord: ord, tekst: tekst };
    innhald.querySelectorAll("[data-kort]").forEach(function (k) {
      k.addEventListener("click", function () {
        var d = Object.assign({}, data, { slag: k.dataset.kort });
        lagKort(k, d);
      });
    });
    hent(ordAdr(ord), innhald.querySelector(".flak-svar"), nummer);
  }

  function trykkNamn(knapp) {
    if (!knapp.dataset.rolle) return;
    var r = opna({ el: knapp }, VENTAR);
    if (!r) return;
    var nummer = ++tal;
    // Knappen kann ha lege i kopien under ei eldre rift; rifta gjev
    // same knappen i originalen.
    merkt = r.el || knapp;
    merkt.classList.add("trykt");
    hent(veg("/rolle/" + encodeURIComponent(BOK) + "/" +
      encodeURIComponent(knapp.dataset.rolle)), innhald, nummer);
  }

  document.addEventListener("click", function (e) {
    if (e.target.closest(".rift")) return;
    var namn = e.target.closest(".talar, .rollenamn");
    if (namn) { trykkNamn(namn); return; }
    if (e.target.closest("a, button, input, label")) {
      latAtt();
      return;
    }
    var flate = tekstflate(e.target);
    var vald = window.getSelection();
    if (flate && (!vald || vald.isCollapsed)) {
      var funne = ordVed(e.clientX, e.clientY);
      if (funne) { trykkOrd(e, flate, funne); return; }
    }
    latAtt();
  });

  // Uppslaget byrjar alt naar fingeren eller musa gjeng ned, so svaret
  // er paa veg fyrr klikket er ferdig.
  document.addEventListener("pointerdown", function (e) {
    if (e.button !== 0 || e.target.closest(".rift, a, button")) return;
    if (!tekstflate(e.target)) return;
    var funne = ordVed(e.clientX, e.clientY);
    if (funne) tekstAv(ordAdr(funne.ord)).catch(function () {});
  });

  // Ordet under musa fær ein prikka strek (::highlight(peik) i
  // stil.css) og peikarhand, so ein ser at kvart ord kan slaast upp.
  // Berre med mus: paa ein skjerm utan peikar finst det inkje «under».
  var PEIK = window.CSS && CSS.highlights && window.Highlight &&
    window.matchMedia && matchMedia("(hover: hover)").matches;
  var peikRam = 0, peikHending = null;
  function peik() {
    peikRam = 0;
    var e = peikHending, funne = null;
    if (e && e.target.closest &&
        !e.target.closest(".rift, a, button") && tekstflate(e.target)) {
      funne = ordVed(e.clientX, e.clientY);
    }
    if (funne) CSS.highlights.set("peik", new Highlight(funne.range));
    else CSS.highlights.delete("peik");
    document.documentElement.classList.toggle("peikar-ord", !!funne);
  }
  if (PEIK) {
    document.addEventListener("pointermove", function (e) {
      if (e.pointerType !== "mouse") return;
      peikHending = e;
      if (!peikRam) peikRam = requestAnimationFrame(peik);
    }, { passive: true });
    document.documentElement.addEventListener("mouseleave", function () {
      peikHending = null; peik();
    });
  }

  // Escape og htmx-byte tek rift.js seg av.
})();
