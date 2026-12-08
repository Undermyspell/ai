// Menüs der Kopfleiste (Bot ▾, Labor ▾, Jahr, Suche): <details data-menu>.
// Ein Klick daneben oder Escape schließt sie, und es ist immer nur eines offen.
(function () {
  "use strict";
  function menus() { return document.querySelectorAll("details[data-menu]"); }
  document.addEventListener("toggle", function (e) {
    var d = e.target;
    if (!(d instanceof HTMLDetailsElement) || !d.hasAttribute("data-menu") || !d.open) return;
    menus().forEach(function (m) { if (m !== d) m.open = false; });
    var input = d.querySelector("input[type=search]");
    if (input) input.focus();
  }, true);
  document.addEventListener("click", function (e) {
    menus().forEach(function (m) { if (m.open && !m.contains(e.target)) m.open = false; });
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") return;
    menus().forEach(function (m) {
      if (!m.open) return;
      m.open = false;
      var s = m.querySelector("summary");
      if (s) s.focus();
    });
  });
})();
