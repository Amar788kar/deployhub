// Applies the stored theme before first paint to avoid a flash.
// A separate file so the Content-Security-Policy can stay at script-src 'self'.
try {
  var t = localStorage.getItem('deployhub.theme');
  if (t) document.documentElement.dataset.theme = t;
} catch (e) {}
