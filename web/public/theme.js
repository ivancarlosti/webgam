// Prepaint theme application.
//
// Loaded synchronously from index.html so a dark-mode operator never sees a
// white flash. Kept dependency free and external because the server's
// Content-Security-Policy forbids inline scripts. The rest of the theme logic
// lives in src/stores/theme.ts and reads the same storage key.
(function () {
  try {
    var stored = localStorage.getItem('webgam.theme');
    var dark =
      stored === 'dark' ||
      ((!stored || stored === 'system') &&
        window.matchMedia('(prefers-color-scheme: dark)').matches);
    if (dark) document.documentElement.classList.add('dark');
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
  } catch (error) {
    /* Private mode: fall back to the system preference through CSS. */
  }
})();
