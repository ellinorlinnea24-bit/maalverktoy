// The login. The passkey is Gehør's, and so are the routes under
// data-accounts (~/gehoer/web/account.js does the same). They give a
// session at Gehør, which the reader trades for its own (auth.go).
// Nothing is kept in this browser but the reader's cookie, so a Gehør
// already signed in here is left as it is.
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const page = document.querySelector("main");
  const base = document.querySelector("meta[name=grunn]").content;
  const invite = location.hash.slice(1); // never sent by the browser

  const b64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf)))
    .replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const fromB64 = (s) => Uint8Array.from(
    atob(s.replace(/-/g, "+").replace(/_/g, "/")),
    (c) => c.charCodeAt(0));

  const send = (url, body) => fetch(url, { method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}) });
  async function post(url, body) {
    const res = await send(url, body);
    if (!res.ok) {
      const e = new Error(url + ": " + res.status);
      e.status = res.status;
      throw e;
    }
    return res.status === 204 ? null : res.json();
  }
  const gehoer = (path, body) =>
    post(page.dataset.accounts + "/" + path, body)
      .catch((e) => { e.atGehoer = true; throw e; });
  const challenge = async () =>
    fromB64((await gehoer("utfordring")).utfordring);

  async function signIn() {
    const cred = await navigator.credentials.get({ publicKey: {
      challenge: await challenge(), rpId: location.hostname,
      userVerification: "preferred", timeout: 120000 } });
    const r = cred.response;
    return gehoer("logg-inn", {
      id: cred.id, konto: b64(r.userHandle),
      clientDataJSON: b64(r.clientDataJSON),
      authenticatorData: b64(r.authenticatorData),
      signature: b64(r.signature) });
  }

  // a new account at Gehør: the same options as Gehør's own page
  async function register() {
    const account = crypto.getRandomValues(new Uint8Array(18));
    const cred = await navigator.credentials.create({ publicKey: {
      challenge: await challenge(),
      rp: { id: location.hostname, name: "Gehør" },
      user: { id: account, name: "Gehør", displayName: "Gehør" },
      pubKeyCredParams: [-7, -8, -257].map(
        (alg) => ({ type: "public-key", alg })),
      authenticatorSelection: { residentKey: "required",
        requireResidentKey: true, userVerification: "preferred" },
      timeout: 120000 } });
    const r = cred.response;
    return gehoer("registrer", {
      konto: b64(account), id: cred.id, key: b64(r.getPublicKey()),
      alg: r.getPublicKeyAlgorithm(),
      clientDataJSON: b64(r.clientDataJSON) });
  }

  const signInWithCode = () =>
    gehoer("kode", { kode: $("code").value.trim() });

  // what went wrong, in plain words; "" when the person said no
  function wordsFor(e) {
    if (e.name === "NotAllowedError" || e.name === "AbortError") return "";
    if (e.status === 403) return "Denne kontoen har ikkje tilgang.";
    if (e.status === 404) return "Kontoen finst ikkje.";
    if (e.status === 429) return "For mange forsøk. Vent eitt minutt.";
    // 502: the reader could not reach Gehør, or got no good answer
    if (e.status === 502 || (e.atGehoer && e.status >= 500)) {
      return "Gehør svarar ikkje no. Prøv att om litt.";
    }
    return "Det gjekk ikkje. Prøv ein gong til.";
  }

  let busy = false;
  async function enter(how) {
    if (busy) return;
    busy = true;
    $("message").textContent = "";
    $("onward").hidden = true;
    try {
      const { okt } = await how();
      const res = await send(base + "/login", { session: okt, invite });
      // the session at Gehør was only for this; it may not have ended
      const still = res.headers.get("X-Gehoer-Still-In")
        ? "Utlogginga frå Gehør svikta. " : "";
      if (!res.ok) {
        $("message").textContent = still + wordsFor(res);
      } else if (still) {
        $("message").textContent = still;
        $("onward").hidden = false;
      } else {
        location.replace(page.dataset.to);
      }
    } catch (e) {
      console.warn(e);
      $("message").textContent = wordsFor(e);
    }
    busy = false;
  }

  $("signin").addEventListener("click", () => enter(signIn));
  $("register").addEventListener("click", () => enter(register));
  $("codeform").addEventListener("submit", (e) => {
    e.preventDefault();
    enter(signInWithCode);
  });
  if (!window.PublicKeyCredential) $("signin").hidden = true;

  // a link opened where the login already is changes only the #
  addEventListener("hashchange", () => location.reload());
  if (invite) {
    post(base + "/login/invite", { invite }).then((inv) => {
      $("title").textContent = "Hei, " + inv.name;
      $("register").hidden = !window.PublicKeyCredential;
    }).catch((e) => {
      $("message").textContent = e.status === 404
        ? "Lenkja er brukt eller har gått ut." : wordsFor(e);
    });
  }
})();
