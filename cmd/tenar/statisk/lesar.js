// Det som er Grammatikken sitt eige: Fraktur eller Antiqua, vegen til ein
// paragraf, gløden der ein landar, og tavlone.
(function () {
  "use strict";

  var rot = document.documentElement;
  var LAGER = "aasen-lesar"; // same lageret som drakta og ljoden
  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  var ark = document.querySelector(".bolk");
  var spine = document.getElementById("spine");

  function settings() {
    try { return JSON.parse(localStorage.getItem(LAGER) || "{}"); }
    catch (e) { return {}; } // utan lager gjeng det fint
  }

  // ---- Fraktur med lang ſ, eller Antiqua med rund s ------------------
  // Lang ſ er ei onnor form av same bokstaven, so Antiqua byter henne ut.
  // Teksten som var, vert teken vare paa, so ein kjem attende. Det som
  // stend um utgaava, er vaart og ikkje boki si; der stend ſ alltid.
  var nodes = [];
  (function () {
    var walk = document.createTreeWalker(ark, NodeFilter.SHOW_TEXT);
    for (var n; (n = walk.nextNode());) {
      if (n.data.indexOf("ſ") >= 0 && !n.parentElement.closest(".colophon")) {
        nodes.push({ node: n, long: n.data, round: n.data.replace(/ſ/g, "s") });
      }
    }
  })();

  // drakt.js set data-letters fyrr sida vert teikna.
  function letters(name) {
    rot.dataset.letters = name;
    nodes.forEach(function (n) {
      n.node.data = name === "antiqua" ? n.round : n.long;
    });
    document.querySelectorAll("button[data-letters]").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.dataset.letters === name));
    });
  }

  // staden er den fyrste blokki som syner. Satsen flyt um naar skrifti
  // vert ei onnor, og lesaren skal verta verande der han las.
  function staden() {
    for (var b = ark.firstElementChild; b; b = b.nextElementSibling) {
      var r = b.getBoundingClientRect();
      if (r.bottom > 0) return { el: b, y: r.top };
    }
    return null;
  }

  // Knappane i sida er teikna inne i tekstnodane (highlights.js), so han
  // lyt taka deim burt fyrst; «letters» segjer fraa.
  document.addEventListener("click", function (e) {
    var b = e.target.closest("button[data-letters]");
    if (!b || b.getAttribute("aria-pressed") === "true") return;
    if (window.Rift) Rift.lukk(true);
    var s = staden();
    document.dispatchEvent(new Event("letters"));
    letters(b.dataset.letters);
    var o = settings();
    o.skrift = b.dataset.letters;
    try { localStorage.setItem(LAGER, JSON.stringify(o)); } catch (err) {}
    if (!s) return;
    document.dispatchEvent(new Event("jump"));
    scrollBy(0, Math.round(s.el.getBoundingClientRect().top - s.y));
  });
  letters(rot.dataset.letters || "fraktur");

  // ---- Hopp ----------------------------------------------------------
  // go rullar til el i denne sida, og let innhaldslista att.
  function go(el) {
    history.replaceState(null, "", "#" + el.id);
    if (window.Rift) Rift.lukk(true);
    spine.open = false;
    blink(el);
  }

  var form = document.querySelector(".paragraph-form");
  form.addEventListener("submit", function (e) {
    e.preventDefault();
    var field = form.elements.nr, n = parseInt(field.value, 10);
    if (!(n >= 1 && n <= +field.dataset.last)) {
      field.setAttribute("aria-invalid", "true");
      field.select();
      return;
    }
    var here = document.getElementById("p" + n);
    field.value = "";
    if (here) go(here);
    else location.href = GRUNN + "/paragraf/" + n;
  });
  form.addEventListener("input", function () {
    form.elements.nr.removeAttribute("aria-invalid");
  });

  // Eit hopp inne i sida: ei yverskrift i lista, eit §-nummer i margen,
  // eller ei tilvising til ein § i same delen.
  document.addEventListener("click", function (e) {
    var a = e.target.closest(".headings a, .paragraf .tal, .tilvis");
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey) return;
    var m = /\/paragraf\/(\d+)$/.exec(a.pathname);
    var el = document.getElementById(m ? "p" + m[1]
      : decodeURIComponent(a.hash.slice(1)));
    if (!el) return;
    e.preventDefault();
    // Attendeknappen skal finna tilvisingi att.
    if (m) history.pushState(null, "", location.href);
    go(el);
  });

  // Klassa maa av att naar gløden er utbrend: rifta kopierer blokki ho
  // skil, og ein animasjon byrjar paa nytt i kopien.
  function blink(el) {
    el.classList.remove("landa");
    void el.offsetWidth; // byrja animasjonen paa nytt
    el.classList.add("landa");
    el.addEventListener("animationend", function av(e) {
      if (e.animationName !== "landing") return;
      el.classList.remove("landa");
      el.removeEventListener("animationend", av);
    });
    var still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    document.dispatchEvent(new Event("jump"));
    el.scrollIntoView({ behavior: still ? "auto" : "smooth",
      block: "start" });
  }

  // Kom ein hit med ein paragraf i adressa, lyser han.
  if (/^#[pt]\d/.test(location.hash)) {
    var landed = document.getElementById(location.hash.slice(1));
    if (landed) setTimeout(function () { blink(landed); }, 60);
  }

  // ---- Tavlor: rad og kolonne under peikaren -------------------------
  // Rada er :hover i stilarket; kolonna lyt reknast ut.
  function column(td, on) {
    var n = td.cellIndex, rows = td.closest("table").rows;
    for (var i = 0; i < rows.length; i++) {
      if (rows[i].cells[n]) rows[i].cells[n].classList.toggle("kolonne", on);
    }
  }
  if (matchMedia("(hover: hover)").matches) {
    ["mouseover", "mouseout"].forEach(function (name) {
      document.addEventListener(name, function (e) {
        var td = e.target.closest(".oppsett td");
        if (td) column(td, name === "mouseover");
      });
    });
  }
})();
