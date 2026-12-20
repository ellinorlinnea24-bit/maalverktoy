// Drakta (ljos eller mørk) fraa same lageret som grammatikken nyttar,
// so biblioteket ser likt ut. Køyrer i <head>, fyrr sida vert teikna.
(function () {
  "use strict";
  var tema = matchMedia("(prefers-color-scheme: dark)").matches
    ? "dark" : "light";
  try {
    var lagra = JSON.parse(localStorage.getItem("aasen-lesar") || "{}");
    if (lagra.tema) tema = lagra.tema;
  } catch (e) { /* utan lager gjeng det fint */ }
  document.documentElement.setAttribute("data-theme", tema);
})();
