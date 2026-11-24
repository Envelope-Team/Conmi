(() => {
  const email = (window.CONMI_SUPPORT?.email || '').trim();
  if (!/^[\w.+-]+@[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)+$/.test(email)) return;
  for (const box of document.querySelectorAll('[data-contact]')) {
    const link = document.createElement('a');
    link.href = 'mailto:' + email;
    link.textContent = email;
    link.className = 'contactlink';
    box.replaceChildren(link);
  }
})();
