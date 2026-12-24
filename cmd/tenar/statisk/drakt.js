// Drakta (ljos eller mørk) fraa same lageret som grammatikken nyttar,
// so biblioteket ser likt ut. Køyrer i <head>, fyrr sida vert teikna.
(function () {
  "use strict";
  var tema = matchMedia("(prefers-color-scheme: dark)").matches
    ? "dark" : "light";
  try {
    var lagra = JSON.parse(localStorage.getItem("aasen-lesar") || "{}");
    if (lagra.tema) tema = lagra.tema;
    if (lagra.skrift === "antiqua") { // bokstavane i Grammatikken
      document.documentElement.dataset.letters = "antiqua";
    }
  } catch (e) { /* utan lager gjeng det fint */ }
  document.documentElement.setAttribute("data-theme", tema);
  // Tidssona, so dagane i øvingi er dagane der lesaren er (kort.go).
  var grunn = document.querySelector('meta[name="grunn"]').content;
  document.cookie = "tenar-tz=" + -new Date().getTimezoneOffset() +
    ";path=" + grunn + "/;max-age=31536000;samesite=lax";
})();
