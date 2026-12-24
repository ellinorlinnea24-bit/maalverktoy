// Prøver kva tid plass.js lagrar staden. Køyrd av TestPlaceSaves;
// aaleine: node testdata/place_test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
const SOURCE = readFileSync(new URL("../statisk/plass.js",
  import.meta.url), "utf8");

// page er ei side med eitt ark, og ei klokka ein stiller sjølv.
function page() {
  let now = 1e6, timers = [], n = 0;
  const on = {}, sent = [], later = [];
  const listen = (type, f) => (on[type] ||= []).push(f);
  const fire = (type) => (on[type] || []).forEach((f) => f({ type }));
  const block = { id: "a2.b7", dataset: {},
    getBoundingClientRect: () => ({ top: 10, bottom: 90 }) };
  const sheet = { querySelectorAll: (q) => q === ".sidetal" ? [] : [block],
    getBoundingClientRect: () => ({ top: -win.scrollY, height: 5000 }) };
  const line = { dataset: { bok: "eiga", del: "1", before: "0",
    part: "10", all: "20" } };
  const document = { documentElement: { scrollHeight: 5000,
    style: { setProperty() {} } }, visibilityState: "visible",
  getElementById: (id) => id === "linja" ? line : null,
  querySelector: (q) => q.startsWith("#innhald .bolk") ? sheet
    : q === ".rift:not(.open)" ? win.moving : null,
  querySelectorAll: () => [], addEventListener: listen };
  const win = { document, scrollY: 0, innerHeight: 800, moving: null,
    location: { hash: "" }, navigator: { onLine: true },
    URLSearchParams, addEventListener: listen,
    getComputedStyle: () => ({ lineHeight: "30px" }),
    requestAnimationFrame: (f) => f(),
    fetch: (u, o) => { sent.push(new Map(o.body)); return Promise.resolve(); },
    Fraakopla: { hending: (h, ago) => later.push({ ...h, ago }) },
    setTimeout: (f, ms) => { timers.push({ id: ++n, at: now + ms, f });
      return n; },
    clearTimeout: (id) => { timers = timers.filter((t) => t.id !== id); },
    Date: { now: () => now } };
  win.window = win;
  vm.runInNewContext(SOURCE, win);
  const wait = (ms) => {
    now += ms;
    const due = timers.filter((t) => t.at <= now);
    timers = timers.filter((t) => t.at > now);
    due.forEach((t) => t.f());
  };
  return { win, sent, later, wait, fire,
    scroll(y) { win.scrollY = y; fire("scroll"); },
    hide() { document.visibilityState = "hidden";
      fire("visibilitychange"); } };
}

{ // ei side som berre er opna, lagrar ingenting
  const p = page();
  p.wait(60000);
  p.fire("pointerdown");
  p.wait(60000);
  p.hide();
  assert.equal(p.sent.length, 0);
}
{ // det eit skript rullar, tel ikkje
  const p = page();
  p.wait(5000);
  p.scroll(300); // nettlesaren set sida attende
  p.fire("click");
  p.fire("pointerdown");
  p.fire("jump");
  p.scroll(600);
  p.wait(5000);
  assert.equal(p.sent.length, 0);
}
{ // lesaren rullar: éin gong, med tidi fraa rullingi
  const p = page();
  p.wait(5000);
  p.fire("wheel");
  p.scroll(100);
  p.wait(300);
  p.scroll(200);
  p.wait(1500);
  assert.equal(p.sent.length, 1);
  assert.equal(p.sent[0].get("blokk"), "a2.b7");
  assert.equal(p.sent[0].get("ago"), "1500");
  p.wait(60000);
  p.hide();
  assert.equal(p.sent.length, 1);
}
{ // ein ny del byrjar paa nytt
  const p = page();
  p.wait(5000);
  p.fire("wheel");
  p.fire("htmx:afterSettle");
  p.scroll(0);
  p.wait(5000);
  assert.equal(p.sent.length, 0);
}
{ // utan nett kjem tidi med i utboksen
  const p = page();
  p.win.navigator.onLine = false;
  p.wait(5000);
  p.fire("keydown");
  p.scroll(400);
  p.wait(900);
  assert.equal(p.later.length, 1);
  assert.equal(p.later[0].ago, 900);
}
