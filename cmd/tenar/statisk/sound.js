// Ljod: eit bank i treet naar ein flyttar seg i biblioteket, og papir som
// rasslar naar ein blar. Han er av til lesaren skrur honom paa («Lyd» i
// registeret). Ljodane vert laga paa staden, so det er ingi fil aa henta.
(function () {
  "use strict";

  var STORE = "aasen-lesar"; // same lageret som drakta
  var TURN = 220; // ms papiret fær rassla fyrr den nye sida kjem
  var context;

  function settings() {
    try { return JSON.parse(localStorage.getItem(STORE) || "{}"); }
    catch (e) { return {}; }
  }
  function on() { return settings().sound === true; }

  // noise er sus i len sekund, sila kring from til to Hz. shape gjev
  // styrken fraa 0 til 1 gjenom ljoden.
  function noise(len, shape, from, to, q, volume) {
    context = context ||
      new (window.AudioContext || window.webkitAudioContext)();
    if (context.state === "suspended") context.resume();
    var n = Math.round(context.sampleRate * len), now = context.currentTime;
    var buffer = context.createBuffer(1, n, context.sampleRate);
    var data = buffer.getChannelData(0);
    for (var i = 0; i < n; i++) {
      data[i] = (Math.random() * 2 - 1) * shape(i / n);
    }
    var source = context.createBufferSource();
    var filter = context.createBiquadFilter(), gain = context.createGain();
    source.buffer = buffer;
    filter.type = "bandpass";
    filter.Q.value = q;
    filter.frequency.setValueAtTime(from, now);
    filter.frequency.exponentialRampToValueAtTime(to, now + len);
    gain.gain.value = volume;
    source.connect(filter).connect(gain).connect(context.destination);
    source.start();
  }
  function rustle() {
    noise(0.3, function (t) {
      return Math.pow(Math.sin(Math.PI * t), 1.5) *
        (0.55 + 0.45 * Math.sin(t * 38));
    }, 1500, 4200, 0.7, 0.16);
  }
  function knock() {
    noise(0.09, function (t) { return Math.pow(1 - t, 5); },
      240, 150, 2.2, 0.9);
    noise(0.03, function (t) { return Math.pow(1 - t, 4); },
      1400, 900, 1, 0.1);
  }

  function sync() {
    var b = document.getElementById("sound");
    if (b) b.setAttribute("aria-pressed", String(on()));
  }

  document.addEventListener("click", function (e) {
    if (e.target.closest("#sound")) {
      var o = settings();
      o.sound = !o.sound;
      try { localStorage.setItem(STORE, JSON.stringify(o)); }
      catch (err) { return; }
      sync();
      if (o.sound) knock();
      return;
    }
    if (!on()) return;
    if (e.target.closest("[data-byt], #shelf-list a, #modes button")) {
      knock();
      return;
    }
    var a = e.target.closest("a.turn");
    if (!a || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey ||
        e.button) return;
    // Ljoden døyr med sida, so ho ventar til han er høyrd.
    e.preventDefault();
    rustle();
    setTimeout(function () { location.href = a.href; }, TURN);
  });

  window.Sound = { sync: sync };
  sync();
})();
