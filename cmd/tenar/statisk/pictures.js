// Pictures on dark paper. Line art, a publisher's mark or a diagram is
// ink on white: there it gets the page for its paper, and light ink.
// A shaded drawing on white keeps its paper, but not so glaring. The
// rest, photographs and all, is left alone. The looks are in
// bibliotek.css (.line-art, .on-white).
(function () {
  "use strict";
  var SIDE = 200, WHITE = 232;
  var root = document.documentElement;

  // pixels gives the picture small, on white, with its own tones.
  function pixels(img) {
    var w = img.naturalWidth, h = img.naturalHeight;
    var k = Math.min(1, SIDE / Math.max(w, h));
    var c = document.createElement("canvas");
    c.width = Math.max(1, Math.round(w * k));
    c.height = Math.max(1, Math.round(h * k));
    var g = c.getContext("2d", { willReadFrequently: true });
    g.fillStyle = "#fff";
    g.fillRect(0, 0, c.width, c.height);
    g.imageSmoothingEnabled = false;
    g.drawImage(img, 0, 0, c.width, c.height);
    return g.getImageData(0, 0, c.width, c.height);
  }

  function most(tones, n) {
    return Object.keys(tones).map(function (t) { return tones[t]; })
      .sort(function (a, b) { return b - a; }).slice(0, n)
      .reduce(function (a, b) { return a + b; }, 0);
  }

  // measure gives shares from 0 to 1. dark, colour and few are shares
  // of the ink, that is, of what is not white.
  function measure(d) {
    var p = d.data, w = d.width, h = d.height, n = w * h;
    var ink = 0, dark = 0, colour = 0, edge = 0, edgeWhite = 0;
    var tones = {}, frame = {};
    for (var i = 0; i < n; i++) {
      var r = p[4 * i], g = p[4 * i + 1], b = p[4 * i + 2];
      var hi = Math.max(r, g, b), lo = Math.min(r, g, b);
      var tone = (r >> 4) + " " + (g >> 4) + " " + (b >> 4);
      var x = i % w;
      if (x === 0 || x === w - 1 || i < w || i >= n - w) {
        edge++;
        frame[tone] = (frame[tone] || 0) + 1;
        if (lo >= WHITE) edgeWhite++;
      }
      if (lo >= WHITE) continue;
      ink++;
      if (hi < 90) dark++;
      if (hi - lo > 40) colour++;
      tones[tone] = (tones[tone] || 0) + 1;
    }
    ink = ink || 1;
    return { white: 1 - ink / n, edge: edgeWhite / edge,
      frame: most(frame, 1) / edge, dark: dark / ink,
      colour: colour / ink, few: most(tones, 5) / ink,
      tones: Object.keys(tones).length };
  }

  // judge gives the class for a picture. side is the shorter one, in
  // its own pixels. The bounds are set by some hundred pictures from
  // real books.
  function judge(m, side) {
    // Ornaments and marks are small, and cut so close that the ink
    // meets the edge.
    if (side <= 130 && m.white >= 0.45 && m.edge >= 0.3 &&
        m.tones <= 110) return "line-art";
    var pencil = m.dark < 0.1 && m.colour < 0.5 && m.tones > 120;
    if (m.white >= 0.8 && !pencil) return "line-art";
    if (m.edge >= 0.9) {
      if (m.white >= 0.4 && m.dark >= 0.55 && m.few >= 0.55 &&
          m.colour < 0.03) return "line-art"; // heavy ink
      if (m.white >= 0.6 && m.colour >= 0.9 && m.few >= 0.9) {
        return "line-art"; // a mark in one colour
      }
    }
    var paper = m.edge >= 0.9 ? 0.3 : 0.6;
    return m.white >= paper ? "on-white" : "";
  }

  function look(img) {
    var is = "";
    try {
      var side = Math.min(img.naturalWidth, img.naturalHeight);
      if (side) is = judge(measure(pixels(img)), side);
    } catch (e) { /* cannot be read: shown as it is */ }
    if (is) img.classList.add(is);
    img.classList.add("looked");
  }

  function done(e) {
    if (e.target.matches && e.target.matches(".bokark img")) {
      look(e.target);
    }
  }
  // Load does not bubble, but it can be caught on the way down.
  document.addEventListener("load", done, true);
  document.addEventListener("error", done, true);
  root.classList.add("looks");
  document.querySelectorAll(".bokark img").forEach(function (img) {
    if (img.complete) look(img);
  });
})();
