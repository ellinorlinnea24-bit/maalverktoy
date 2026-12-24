// Forkortingane i Grammatikken. Aasen forklaarar deim sjølv fremst i boki,
// og ei forkorting i teksten opnar seg som eit ord, med hans eigi
// forklaaring (bibliotek.js). Lista ligg i sida, so det gjeng utan nett.
//
// Ein bokstav aaleine kann vera mangt: «N.» er Norſk, Nominativ, Neutrum
// eller berre bokstaven N. Difor lyt det som stend ikring, vera slik det
// er kring forkortingi (SINGLE). Er det tvil, vert ordet slege upp som
// eit vanleg ord.
window.Abbreviations = (function () {
  "use strict";

  var data = document.getElementById("abbreviations");
  if (!data) return null;

  var LETTER = /[\p{L}\p{M}]/u;
  var NEW = /^\s+(?:I|Den|Det|Dette|De|Imellem|Anm|Om|Men|Her|Af)(?!\p{L})/u;
  var forms = [];
  JSON.parse(data.textContent).forEach(function (a) {
    a.forms.forEach(function (f) { forms.push({ key: f, full: a.full }); });
  });
  // Den lengste fyrst: «G. N.» vinn yver «N.».
  forms.sort(function (a, b) { return b.key.length - a.key.length; });

  // Kva som lyt standa fyre og etter ein bokstav aaleine.
  var foreign = function (before, after) {
    return /^\s+[\p{L}`]/u.test(after) && !NEW.test(after) &&
      !/^\s+[A-ZÆØÅ]\./.test(after);
  };
  var SINGLE = {
    "D.": foreign,
    "T.": foreign,
    // Med liten bokstav etter, og ikkje i «F. ei; N. eitt» (Neutrum) eller
    // «N. g. Love» (Norges gamle).
    "N.": function (before, after) {
      return /^\s+\p{Ll}/u.test(after) && !/^\s+(?:og|g\.|gamle)/.test(after) &&
        !/F(?:em)?\.\s+[^.]{1,12}[.,;]\s+$/.test(before);
    },
    "m.": function (before, after) {
      return /(?:[^†],|\(|\bfor|eller)\s*$/.test(before) &&
        !/^\s+(?:fl|s)\./.test(after) &&
        !(/\($/.test(before) && /^\s+\p{L}{2}/u.test(after)); // «med»
    },
    "v.": function (before) {
      return /\p{L}{2,},\s*$/u.test(before);
    }
  };

  // find gjev forkortingi som stend yver plassen i i text, eller null.
  function find(text, i) {
    text = text.replace(/ſ/g, "s").replace(/\s/g, " ");
    for (var k = 0; k < forms.length; k++) {
      var key = forms[k].key;
      var a = text.indexOf(key, Math.max(0, i - key.length + 1));
      if (a < 0 || a > i || LETTER.test(text[a - 1] || "")) continue;
      var rule = SINGLE[key];
      if (rule && !rule(text.slice(Math.max(0, a - 24), a),
        text.slice(a + key.length, a + key.length + 24))) continue;
      return { key: key, full: forms[k].full, from: a, to: a + key.length };
    }
    return null;
  }

  // at gjev forkortingi range er ein del av i block, med heile hennar
  // range.
  function at(block, range) {
    var walk = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
    var text = "", nodes = [], i = -1;
    for (var n; (n = walk.nextNode());) {
      if (n === range.startContainer) i = text.length + range.startOffset;
      nodes.push({ node: n, from: text.length });
      text += n.data;
    }
    var hit = i >= 0 && find(text, i);
    if (!hit) return null;
    var r = document.createRange();
    nodes.forEach(function (e) {
      var end = e.from + e.node.length;
      if (hit.from >= e.from && hit.from < end) {
        r.setStart(e.node, hit.from - e.from);
      }
      if (hit.to > e.from && hit.to <= end) {
        r.setEnd(e.node, hit.to - e.from);
      }
    });
    return { ord: hit.key, full: hit.full, range: r };
  }

  return { find: find, at: at };
})();
