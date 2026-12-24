// The library has moved. What was done offline is still in this browser,
// and only a page at this address can read it. So it is sent first, and
// the browser goes on to the new address when nothing is left.
(async () => {
  "use strict";
  const { to, login } = document.querySelector("main").dataset;
  const $ = (id) => document.getElementById(id);
  $("again").addEventListener("click", () => location.reload());
  $("onward").href = to + location.hash;

  let left = "trouble";
  try { left = await Fraakopla.flush(); } catch (e) { console.warn(e); }
  if (left === "signed out") {
    location.replace(login + encodeURIComponent(location.hash));
  } else if (left === "") {
    await Fraakopla.leave().catch((e) => console.warn(e));
    location.replace($("onward").href);
  } else {
    $("message").textContent = "Noko du gjorde utan nett, er ikkje " +
      "sendt enno.";
    $("again").hidden = $("onward").hidden = false;
  }
})();
