// Light, dark, or the setting of the operating system. Loaded at the start of <body>, so that the page does not flash.
(function () {
  var systemDark = window.matchMedia('(prefers-color-scheme: dark)');

  function applyTheme() {
    var saved = localStorage.getItem('theme');
    var theme = saved === 'light' || saved === 'dark' ? saved : 'auto';
    document.body.classList.toggle('dark-mode', theme === 'dark' || (theme === 'auto' && systemDark.matches));
    document.querySelectorAll('[data-theme]').forEach(function (btn) {
      btn.classList.toggle('active', btn.dataset.theme === theme);
      btn.setAttribute('aria-pressed', btn.dataset.theme === theme);
    });
  }

  applyTheme();
  systemDark.addEventListener('change', applyTheme);
  document.addEventListener('DOMContentLoaded', function () {
    applyTheme();
    document.querySelectorAll('[data-theme]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        localStorage.setItem('theme', btn.dataset.theme);
        applyTheme();
      });
    });
  });
})();
