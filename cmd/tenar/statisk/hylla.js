// Biblioteksida: eit val byter ut hylla utan at sida blinkar eller
// rullar, og leitefeltet leitar medan ein skriv. Kvar vising er ei
// vanleg adressa, so alt verkar utan dette skriptet òg.
(function () {
  "use strict";

  var grunnMerke = document.querySelector('meta[name="grunn"]');
  var GRUNN = grunnMerke ? grunnMerke.content : "";
  var BITAR = ["her", "teljing", "sortering", "visingar", "samling"];
  var leit = document.getElementById("leit"), felt = leit.elements.q;
  var nr = 0, timar;

  // byt hentar visingi og set henne inn. Kvar spalta stend der ho var
  // rulla, og det ein trykte paa, held fokus.
  function byt(adr, historie) {
    var min = ++nr;
    return fetch(adr).then(function (r) {
      if (!r.ok || r.redirected) throw new Error(r.status);
      return r.text();
    }).then(function (html) {
      if (min !== nr) return;
      var ny = new DOMParser().parseFromString(html, "text/html");
      var rull = {}, fokus = merke(document.activeElement);
      document.querySelectorAll("[data-rull]").forEach(function (u) {
        rull[u.dataset.rull] = u.scrollTop;
      });
      BITAR.forEach(function (id) {
        document.getElementById(id).replaceWith(ny.getElementById(id));
      });
      document.querySelectorAll("[data-rull]").forEach(function (u) {
        u.scrollTop = rull[u.dataset.rull] || 0;
      });
      if (fokus) {
        var l = Array.prototype.find.call(
          document.querySelectorAll("[data-byt]"),
          function (a) { return merke(a) === fokus; });
        if (l) l.focus({ preventScroll: true });
      }
      if (historie === "ny") history.pushState(null, "", adr);
      else if (historie) history.replaceState(null, "", adr);
    }).catch(function () { if (min === nr) location.href = adr; });
  }

  // merke kjenner att ei lenkje etter byttet, naar adressa er ei onnor.
  function merke(a) {
    if (!a || !a.matches || !a.matches("[data-byt]")) return "";
    var u = a.closest("[data-rull], [id]");
    return (u ? u.dataset.rull || u.id : "") + "|" + (a.dataset.sort ||
      a.dataset.vis || (a.querySelector("span") || a).textContent);
  }

  document.addEventListener("click", function (e) {
    var a = e.target.closest("[data-byt]");
    if (!a || e.metaKey || e.ctrlKey || e.shiftKey || e.button) return;
    e.preventDefault();
    clearTimeout(timar);
    var q = new URL(a.href).searchParams;
    felt.value = q.get("q") || "";
    byt(a.href, "ny");
    if (a.dataset.sort || a.dataset.vis) {
      fetch(GRUNN + "/hylla", { method: "POST", body: new URLSearchParams({
        sort: q.get("sort"), vis: q.get("vis") }) }).catch(function () {});
    }
  });

  function adresse() {
    var q = new URLSearchParams(new FormData(leit));
    Array.from(q.keys()).forEach(function (n) {
      if (!q.get(n)) q.delete(n);
    });
    return leit.action + "?" + q;
  }
  felt.addEventListener("input", function () {
    clearTimeout(timar);
    timar = setTimeout(function () { byt(adresse(), "same"); }, 120);
  });
  leit.addEventListener("submit", function (e) {
    e.preventDefault();
    clearTimeout(timar);
    byt(adresse(), "same");
  });
  addEventListener("popstate", function () {
    felt.value = new URLSearchParams(location.search).get("q") || "";
    byt(location.href);
  });
  // Skraastreken gjeng til leitefeltet, som i dei fleste bibliotek.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "/" || e.target.closest("input")) return;
    e.preventDefault();
    felt.focus();
  });

  // Attende-knappen kann henta sida or minnet med gamle bokmerke.
  addEventListener("pageshow", function (e) {
    if (e.persisted) location.reload();
  });
})();
