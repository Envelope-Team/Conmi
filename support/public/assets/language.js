(() => {
  const current = document.documentElement.lang;
  const url = new URL(location.href);
  const requested = url.searchParams.get('lang');
  const valid = value => value === 'en' || value === 'ru';
  let saved;
  try { saved = localStorage.getItem('conmi.language'); } catch {}
  const browser = (navigator.languages || [navigator.language]).map(s => s.toLowerCase().split('-')[0]).find(valid) || 'en';
  // Explicit English URLs are shareable. Unprefixed URLs use the preferred language.
  const target = valid(requested) ? requested : current === 'en' ? 'en' : valid(saved) ? saved : browser;
  if (valid(requested)) {
    try { localStorage.setItem('conmi.language', requested); } catch {}
    url.searchParams.delete('lang');
  }
  if (target !== current) {
    url.pathname = (target === 'en' ? '/en' : '') + url.pathname.replace(/^\/en(?=\/)/, '');
    if (target === 'ru') url.searchParams.set('lang', 'ru');
    location.replace(url);
  } else if (valid(requested)) {
    // Retain the explicit link if the browser cannot persist the choice.
    try { if (localStorage.getItem('conmi.language') === requested) history.replaceState(null, '', url); } catch {}
  }
})();
