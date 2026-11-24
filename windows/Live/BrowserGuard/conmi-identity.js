// Expose the public recipient code only to the local Conmi UI. No policy commands cross this bridge.
if (location.origin === 'http://127.0.0.1:18743' && location.pathname === '/') {
  const publish = async () => {
    const {clientCode} = await chrome.storage.local.get('clientCode');
    if (/^[A-F0-9]{16}$/.test(clientCode)) {
      document.documentElement.dataset.conmiRecipient = clientCode;
      window.dispatchEvent(new Event('conmi-extension-ready'));
    }
  };
  publish();
  chrome.storage.onChanged.addListener((changes, area) => {
    if (area === 'local' && changes.clientCode) publish();
  });
}
