// Kopierknopf der Öffentlich-Seite. Delegiert am document, damit er auch nach
// jedem HTMX-Tausch der Statuskarten noch funktioniert. Getauscht wird nur
// die Beschriftung ([data-copy-label]), das Icon bleibt stehen.
document.addEventListener('click', function (e) {
  var btn = e.target.closest('[data-copy]');
  if (!btn || !navigator.clipboard) return;
  var label = btn.querySelector('[data-copy-label]') || btn;
  navigator.clipboard.writeText(btn.dataset.copy).then(function () {
    var before = label.textContent;
    label.textContent = 'Kopiert';
    btn.classList.add('is-copied');
    setTimeout(function () {
      label.textContent = before;
      btn.classList.remove('is-copied');
    }, 1200);
  });
});
