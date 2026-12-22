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
    u = null;
    if (bord) { bord.remove(); bord = null; }
    // Arket vert liggjande der det ligg: neste ordet skal ikkje flytta
    // det att og fram.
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

  function ordAdr(ord, maal) {
    return veg("/ord?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(BOK) + (maal ? "&maal=" + maal : ""));
  }

  // maalVed gjev maalet paa den sida av eit strofepar flata stend paa.
  function maalVed(flate) {
    var s = flate.closest(".strofepar .side");
    return s ? s.lang : "";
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

  // strofaAv gjev heile strofa ei versline stend i, med skraastrek
  // millom linone. Éi line aaleine er sjeldan ei meining.
  function strofaAv(lina) {
    var side = lina.closest(".strofepar .side"), liner;
    if (side) {
      liner = Array.prototype.slice.call(side.querySelectorAll(".vers"));
    } else {
      var a = lina;
      var fyrre = function (e) {
        var p = e.previousElementSibling;
        return !e.matches(".strofe") && p && p.matches(".vers") ? p : null;
      };
      while (fyrre(a)) a = fyrre(a);
      for (liner = [a]; (a = a.nextElementSibling) &&
        a.matches(".vers:not(.strofe)");) liner.push(a);
    }
    return liner.map(function (l) {
      return l.textContent.replace(/\s+/g, " ").trim();
    }).filter(function (t) { return !/^\d*\.?$/.test(t); }).join(" / ");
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

  // ---- Flisene -------------------------------------------------------
  // Uppslaget i rifta er eit samandrag. Det fulle ligg i flisene: kvar
  // modul er eit blad papir paa skrivebordet, til høgre for arket naar
  // det er plass til ei spalta, elles i gapet under samandraget. Lesaren
  // vel kva modular som er opne, og valet vert hugsa til neste ord.
  var MODULAR = [
    ["ordbok", "Ordbøker"], ["upphav", "Upphav"],
    ["boygning", "Bøygning"], ["sitat", "Sitat"]
  ];
  var FRAA_SOGA = { upphav: true, boygning: true, sitat: true };
  var LAGER = "opne-modular";
  var BORDLUFT = 32;  // luft mellom arket og flisene
  var MINST = 260;    // smalaste flis paa bordet
  var u = null;       // uppslaget som er ope
  var bord = null;    // spalta paa skrivebordet, naar ho finst

  function opneModular() {
    try {
      var l = JSON.parse(localStorage.getItem(LAGER));
      if (Array.isArray(l)) return l;
    } catch (e) {}
    return ["upphav"];
  }
  function lagreModular(l) {
    try { localStorage.setItem(LAGER, JSON.stringify(l)); } catch (e) {}
  }
  function smal() { return innerWidth < 600; }

  function sogaAdr(ord, maal) {
    return veg("/soga?ord=" + encodeURIComponent(ord) + "&bok=" +
      encodeURIComponent(BOK) + (maal ? "&maal=" + maal : ""));
  }

  function reinKlassa(k) {
    return (k || "").replace(/[·,]/g, " ").replace(/\s+/g, " ").trim();
  }

  // klassedel vel den delen av ei flis som høver til ordklassa i
  // samandraget (eller den lesaren bytte til): fyrst heile klassa,
  // so berre ordklassa, so den fyrste.
  function klassedel(rot) {
    var delar = rot.querySelectorAll(".klassedel");
    if (!delar.length) return null;
    var k = reinKlassa(u.vald || u.klassa), ord = k.split(" ")[0];
    var val = null;
    delar.forEach(function (d) {
      if (!val && reinKlassa(d.dataset.klassa) === k) val = d;
    });
    delar.forEach(function (d) {
      if (!val && reinKlassa(d.dataset.klassa).split(" ")[0] === ord) {
        val = d;
      }
    });
    return val || delar[0];
  }

  function mal(namn) {
    var t = document.createElement("template");
    t.innerHTML = u.maler[namn].html;
    return t.content;
  }

  // visFormer fyller «Former» i samandraget fraa bøygningsflisa.
  function visFormer() {
    var p = innhald && innhald.querySelector(".samandrag .former");
    if (!p || !u.maler.boygning) return;
    var d = klassedel(mal("boygning"));
    var f = d && d.dataset.former;
    if (!f) { p.hidden = true; return; }
    var l = f.split(" · ");
    p.lastElementChild.innerHTML = "<b>" + esc(l[0]) + "</b>" +
      (l.length > 1 ? " · " + l.slice(1).map(esc).join(" · ") : "");
    p.hidden = false;
  }

  // teiknRad: ein knapp per modul. Ein modul som er paa veg, stend
  // grautt; ein som ikkje fanst for dette ordet, fell burt.
  function teiknRad() {
    var rad = innhald && innhald.querySelector(".modular");
    if (!rad) return;
    var opne = opneModular(), h = "";
    MODULAR.forEach(function (m) {
      var namn = m[0], mm = u.maler[namn];
      var ferdig = FRAA_SOGA[namn] ? u.sogaFerdig : u.ordFerdig;
      if (!mm && ferdig) return;
      h += '<button type="button" data-modul="' + namn + '"' +
        (mm ? ' aria-pressed="' + (opne.indexOf(namn) >= 0) + '"'
          : " disabled") + ">" + m[1] +
        (mm && mm.tal ? ' <span class="tal">' + esc(mm.tal) + "</span>"
          : "") + "</button>";
    });
    rad.innerHTML = h;
  }

  function nyFlis(namn) {
    var f = document.createElement("section");
    f.className = "flis papir";
    f.dataset.modul = namn;
    f.appendChild(mal(namn));
    var x = document.createElement("button");
    x.type = "button";
    x.className = "lat-att knapp";
    x.setAttribute("aria-label", "Lat att");
    x.textContent = "×";
    f.insertBefore(x, f.children[1] || null);
    var delar = f.querySelectorAll(".klassedel");
    if (delar.length > 1) {
      var val = klassedel(f), byte = document.createElement("p");
      byte.className = "klassebyte";
      byte.textContent = "Òg som";
      delar.forEach(function (d) {
        if (d === val) return;
        d.hidden = true;
        var b = document.createElement("button");
        b.type = "button";
        b.className = "i-tekst";
        b.dataset.klassa = d.dataset.klassa;
        b.textContent = d.dataset.klassa.split(" · ")[0];
        byte.appendChild(b);
      });
      f.appendChild(byte);
    }
    return f;
  }

  // leggFliser legg dei opne flisene paa bordet eller i gapet.
  // flyttArk gjev plass til flisene attmed arket, eller legg arket
  // attende midt paa bordet. Oppsettet vert rett med ein gong; det ein
  // ser, er ein transform som glid fraa den gamle staden, so
  // nettlesaren teiknar arket éin gong og berre skyv det. Gjev rommet
  // til høgre for arket.
  var GLID = 260, gliande = [];
  function flyttArk(vil) {
    gliande.forEach(function (a) { a.finish(); });
    gliande = [];
    var rot = document.documentElement;
    var ark = document.querySelector(".ark-flate") ||
      document.querySelector("#innhald .bolk");
    if (!ark) return 0;
    var rom = function () {
      return rot.clientWidth - ark.getBoundingClientRect().right -
        BORDLUFT - 24;
    };
    var alle = Array.prototype.slice.call(document.querySelectorAll(
      ".ark-flate, #innhald .bolk, .delnav"));
    var fyrr = alle.map(function (e) { return e.getBoundingClientRect(); });
    var hadde = rot.classList.contains("med-fliser");
    rot.classList.remove("med-fliser");
    // Er det rom nok der arket ligg, rører me det ikkje.
    if (vil && rom() < MINST) {
      rot.classList.add("med-fliser");
      if (rom() < MINST) rot.classList.remove("med-fliser");
    }
    var plass = rom();
    if (rot.classList.contains("med-fliser") !== hadde &&
        !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      alle.forEach(function (e, i) {
        var d = fyrr[i].left - e.getBoundingClientRect().left;
        var syner = fyrr[i].bottom > 0 && fyrr[i].top < innerHeight;
        if (!d || !syner) return;
        gliande.push(e.animate(
          [{ transform: "translateX(" + d + "px)" }, { transform: "none" }],
          { duration: GLID, easing: "cubic-bezier(0.32, 0, 0.24, 1)" }));
      });
    }
    return plass;
  }

  function leggFliser() {
    if (!u || !ope()) return;
    var gap = innhald.querySelector(".fliser.i-gapet");
    var rift = innhald.closest(".rift");
    var ark = rift && rift.closest("#innhald .bolk, .ark-flate");
    var opne = opneModular().filter(function (n) { return u.maler[n]; });
    if (smal()) opne = opne.slice(-2);
    var namn = MODULAR.map(function (m) { return m[0]; })
      .filter(function (n) { return opne.indexOf(n) >= 0; });
    gap.innerHTML = "";
    var nytt = !bord;
    if (bord) { bord.remove(); bord = null; }
    // Er det ikkje plass til ei flis attmed arket, gjeng ho i gapet.
    // Berre valet til lesaren flytter arket; eit ord utan flisar gjer
    // det ikkje, for daa vilde arket fara att og fram.
    var rom = flyttArk(!smal() && opneModular().length > 0);
    var maal = gap;
    if (ark && rom >= MINST && namn.length) {
      // Kanten av det øvre stykket er der gapet byrjar. Høgrekanten er
      // rekna or rommet, for arket kann vera midt i glidingi.
      var topp = rift.querySelector(".riftstykke.over")
        .getBoundingClientRect().bottom;
      var hogre = document.documentElement.clientWidth - rom -
        BORDLUFT - 24;
      bord = document.createElement("div");
      bord.className = "fliser paa-bordet" + (nytt ? " nytt" : "");
      bord.style.left = (hogre + BORDLUFT + scrollX) + "px";
      bord.style.top = (topp + scrollY) + "px";
      bord.style.setProperty("--flisbreidd", Math.min(340, rom) + "px");
      bord.addEventListener("click", paaKlikk);
      document.body.appendChild(bord);
      maal = bord;
    }
    namn.forEach(function (n) { maal.appendChild(nyFlis(n)); });
  }

  function veksle(namn) {
    var l = opneModular(), i = l.indexOf(namn);
    if (i >= 0) l.splice(i, 1);
    else l.push(namn);
    lagreModular(l);
    teiknRad();
    leggFliser();
  }

  function paaKlikk(e) {
    var b = e.target.closest("button");
    if (!b || !u) return;
    if (b.dataset.modul) veksle(b.dataset.modul);
    else if (b.classList.contains("lat-att")) {
      veksle(b.closest(".flis").dataset.modul);
    } else if (b.dataset.klassa) {
      u.vald = b.dataset.klassa;
      visFormer();
      leggFliser();
    } else if (b.dataset.kort) {
      lagKort(b, Object.assign({}, u.data, { slag: b.dataset.kort }));
    }
  }

  function mottak(html, nummer, fraaSoga) {
    if (nummer !== tal || !u) return;
    var t = document.createElement("template");
    t.innerHTML = html;
    var sm = t.content.querySelector(".samandrag");
    if (sm) {
      innhald.querySelector(".samandrag").replaceWith(sm);
      u.klassa = sm.dataset.klassa || "";
    }
    t.content.querySelectorAll("template[data-modul]").forEach(function (m) {
      u.maler[m.dataset.modul] = { html: m.innerHTML,
        tal: m.dataset.tal || "" };
    });
    if (fraaSoga) u.sogaFerdig = true;
    else u.ordFerdig = true;
    visFormer();
    teiknRad();
    leggFliser();
  }

  var gjenteikn = 0;
  addEventListener("resize", function () {
    clearTimeout(gjenteikn);
    gjenteikn = setTimeout(leggFliser, 120);
  });

  function trykkOrd(e, flate, funne) {
    var nr = 0, del = 0, tekst;
    var replikk = flate.closest(".replikk");
    if (stykke) {
      del = parseInt(stykke.dataset.del || "0", 10);
      if (replikk) nr = parseInt(replikk.dataset.nr, 10);
      // Ein replikk er heil; i ei bok er setningi nok.
      tekst = replikk ? flate.textContent.replace(/\s+/g, " ").trim()
        : flate.matches(".bokark .vers") ? strofaAv(flate)
        : setningAv(flate, funne.range);
    } else {
      var bolk = flate.closest(".bolk");
      del = parseInt(bolk ? bolk.dataset.del : "0", 10);
      tekst = setningAv(flate, funne.range);
    }
    var ord = funne.ord, maal = maalVed(flate);
    var r = opna({ range: funne.range },
      '<div class="samandrag"><p class="hovud"><span class="ord">' +
      esc(ord) + "</span></p>" + VENTAR + "</div>" +
      '<div class="modulrad"><span class="modular"></span>' +
      '<span class="skil"></span>' +
      '<button type="button" class="kortknapp" data-kort="ord">' +
      "Lag kort</button>" +
      (nr ? '<button type="button" class="kortknapp" ' +
        'data-kort="replikk">Kort av replikken</button>' : "") +
      "</div>" + '<div class="fliser i-gapet"></div>');
    if (!r) return;
    var nummer = ++tal;
    if (window.CSS && CSS.highlights && window.Highlight) {
      CSS.highlights.set("trykt", new Highlight(r.range || funne.range));
    }
    u = { maler: {}, klassa: "", vald: "", ordFerdig: false,
      sogaFerdig: false,
      data: { bok: BOK, del: del, nr: nr, ord: ord, tekst: tekst } };
    innhald.addEventListener("click", paaKlikk);
    teiknRad();
    leggFliser();
    tekstAv(ordAdr(ord, maal)).then(function (html) {
      mottak(html, nummer, false);
    }).catch(function () {
      if (nummer !== tal || !u) return;
      innhald.querySelector(".samandrag").innerHTML =
        '<p class="feil">–</p>';
      u.ordFerdig = true;
      teiknRad();
    });
    tekstAv(sogaAdr(ord, maal)).then(function (html) {
      mottak(html, nummer, true);
    }).catch(function () {
      if (nummer !== tal || !u) return;
      u.sogaFerdig = true;
      teiknRad();
    });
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
    if (e.target.closest(".rift, .fliser")) return;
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
    var flate = tekstflate(e.target);
    if (!flate) return;
    var funne = ordVed(e.clientX, e.clientY);
    if (!funne) return;
    var maal = maalVed(flate);
    tekstAv(ordAdr(funne.ord, maal)).catch(function () {});
    tekstAv(sogaAdr(funne.ord, maal)).catch(function () {});
  });

  // ---- Visingi av ei tvimaalt bok -----------------------------------
  // Skjemaet verkar utan skript; her byter me paa staden, og strofa
  // lesaren er ved, stend still.
  document.addEventListener("submit", function (e) {
    var b = e.submitter;
    if (!e.target.matches(".visval") || !b) return;
    e.preventDefault();
    latAtt();
    var topp = document.querySelector(".hylletopp")
      .getBoundingClientRect().bottom +
      parseFloat(getComputedStyle(stykke).lineHeight); // ei heil line syner
    var par = Array.prototype.find.call(
      document.querySelectorAll(".strofepar"), function (p) {
        return p.getBoundingClientRect().bottom > topp;
      });
    var y = par && par.getBoundingClientRect().top;
    stykke.dataset.vising = b.value;
    e.target.querySelectorAll("button").forEach(function (k) {
      k.setAttribute("aria-pressed", k === b);
    });
    if (par) scrollBy(0, par.getBoundingClientRect().top - y);
    fetch(e.target.action, { method: "POST", redirect: "manual",
      body: new URLSearchParams({ vising: b.value }) })
      .catch(function () {});
  });

  // Ordet musa kviler paa, fær ein prikka strek (::highlight(peik) i
  // stil.css), so ein ser at kvart ord kan slaast upp. Medan musa er i
  // rørsle, syner han ikkje: ein strek som hoppar fraa ord til ord er
  // uro. Berre med mus: ein fingerskjerm hev inkje «under».
  var PEIK = window.CSS && CSS.highlights && window.Highlight &&
    window.matchMedia && matchMedia("(hover: hover)").matches;
  var KVIL = 160;     // ms musa maa standa still
  var peikTid = 0, peikHending = null, peikSynt = false;
  function peik() {
    var e = peikHending, funne = null;
    if (e && e.target.closest &&
        !e.target.closest(".rift, a, button") && tekstflate(e.target)) {
      funne = ordVed(e.clientX, e.clientY);
    }
    if (funne) CSS.highlights.set("peik", new Highlight(funne.range));
    else CSS.highlights.delete("peik");
    peikSynt = !!funne;
  }
  function burtPeik() {
    clearTimeout(peikTid);
    if (peikSynt) CSS.highlights.delete("peik");
    peikSynt = false;
  }
  if (PEIK) {
    // Teksten flytter seg under musa naar ein trykkjer eller rullar.
    document.addEventListener("pointerdown", burtPeik);
    addEventListener("scroll", burtPeik, { passive: true });
    document.addEventListener("pointermove", function (e) {
      if (e.pointerType !== "mouse") return;
      peikHending = e;
      burtPeik();
      peikTid = setTimeout(peik, KVIL);
    }, { passive: true });
    document.documentElement.addEventListener("mouseleave", function () {
      peikHending = null; clearTimeout(peikTid); peik();
    });
  }

  // Escape og htmx-byte tek rift.js seg av.
})();
