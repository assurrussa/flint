(() => {
  const binding = document.querySelector('meta[name="flint-session-binding"]')?.content;
  if (!binding) return;

  const scope = new URL('./', document.currentScript.src).pathname;
  const session = 'flint:history-session:' + scope;
  let canConfirmBinding = false;
  try {
    if (sessionStorage.getItem(session) !== binding) {
      // Inertia core 3.8.0 keeps both values in tab storage. Rotation must
      // precede Inertia initialization, including on native login documents.
      sessionStorage.removeItem('historyKey');
      sessionStorage.removeItem('historyIv');
      sessionStorage.setItem(session, binding);
    }
    canConfirmBinding = true;
  } catch {
    // The current document can render; a cached copy must revalidate.
  }

  const root = document.documentElement;
  let display;
  window.addEventListener('pagehide', event => {
    if (!event.persisted) return;
    display = [root.style.getPropertyValue('display'), root.style.getPropertyPriority('display')];
    root.style.setProperty('display', 'none', 'important');
  });
  window.addEventListener('pageshow', event => {
    if (!event.persisted) return;
    try {
      if (canConfirmBinding && sessionStorage.getItem(session) === binding) {
        if (display) root.style.setProperty('display', ...display);
        return;
      }
    } catch {
      // Revalidate documents that can no longer read their session binding.
    }
    window.location.reload();
  });
})();
