(() => {
  const binding = document.querySelector('meta[name="flint-session-binding"]')?.content;
  if (!binding) return;

  const script = document.currentScript;
  const scope = new URL('./', script.src).pathname;
  const formResponse = script.hasAttribute('data-flint-history-form-response');
  const session = 'flint:history-session:' + scope;
  try {
    if (sessionStorage.getItem(session) !== binding) {
      // Inertia core 3.8.0 keeps both values in tab storage. Rotation must
      // precede Inertia initialization, including on native login documents.
      sessionStorage.removeItem('historyKey');
      sessionStorage.removeItem('historyIv');
      sessionStorage.setItem(session, binding);
    }
  } catch {
    // History revalidates even when the browser blocks storage.
  }

  const root = document.documentElement;

  function concealDocument() {
    root.style.setProperty('display', 'none', 'important');
  }

  function revalidate(event) {
    // Another tab can change the session without changing this document or
    // its tab storage. Let the server decide what this URL may now show.
    event.stopImmediatePropagation();
    if (formResponse) {
      // Reloading a native response can resubmit its form. Replace the slot
      // with a GET; omit the fragment so this cannot be a same-document visit.
      const url = new URL(window.location.href);
      url.hash = '';
      window.location.replace(url.href);
      return;
    }
    window.location.reload();
  }

  window.addEventListener('popstate', event => {
    const path = window.location.pathname;
    if (path === scope.slice(0, -1) || path.startsWith(scope)) revalidate(event);
  }, true);
  window.addEventListener('pagehide', event => {
    if (event.persisted) concealDocument();
  });
  window.addEventListener('pageshow', event => {
    if (!event.persisted) return;
    concealDocument();
    revalidate(event);
  }, true);
})();
