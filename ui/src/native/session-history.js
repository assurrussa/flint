(() => {
  if (typeof document === 'undefined') return;
  const binding = document.querySelector('meta[name="flint-session-binding"]')?.content;
  const script = document.currentScript;
  // The independent session installs this script synchronously before Inertia.
  // Host login uses the module import only for same-document draft decisions.
  if (script ? !binding : binding) return;
  const base = document.querySelector('meta[name="flint-base-path"]')?.content;
  if (!script && !base) return;
  const scope = script ? new URL('./', script.src).pathname : base.replace(/\/$/, '') + '/';
  const formResponse = script?.hasAttribute('data-flint-history-form-response');
  if (binding) {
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
  }

  const root = document.documentElement;

  function concealDocument() {
    root.style.setProperty('display', 'none', 'important');
  }

  // An Inertia entry can move the address bar before popstate runs. Remember
  // the rendered entry so cancelling a draft warning can traverse back to it.
  const navigation = window.navigation;
  const history = window.history;
  const positionKey = 'flintHistoryPosition';
  let position = 0;
  if (!navigation && history && (!script || script.hasAttribute('data-flint-history-app'))) {
    // Compatibility for browsers without the Navigation API. Add a position
    // only to Inertia's state; host and non-Inertia state are left untouched.
    for (const [method, step] of [['pushState', 1], ['replaceState', 0]]) {
      const write = history[method].bind(history);
      history[method] = (state, title, url) => {
        const next = position + step;
        const data = state && Object.hasOwn(state, 'page') ? { ...state, [positionKey]: next } : state;
        write(data, title, url);
        position = next;
      };
    }
  }

  let from;
  let pending;
  navigation?.addEventListener('navigate', event => {
    if (event.navigationType === 'traverse' && event.destination.sameDocument) {
      from = navigation.currentEntry?.key;
    }
  });

  function currentEntry(event) {
    return navigation ? navigation.currentEntry?.key : event.state?.[positionKey];
  }

  function revalidate() {
    // Another tab can change the session without changing this document or
    // its tab storage. Let the server decide what this URL may now show.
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

  function move(attempt, target) {
    if (navigation) {
      // An absolute key cannot overshoot if another traverse was queued.
      void navigation.traverseTo(target).finished.catch(() => {});
      return;
    }
    if (attempt.correcting) return;
    const correction = {};
    attempt.correcting = correction;
    history.go(target - position);
    // If a queued user traversal shifted the cursor before go() executed,
    // wait for that batch to finish, then correct from the observed entry.
    window.setTimeout(() => {
      if (pending !== attempt || attempt.correcting !== correction) return;
      attempt.correcting = undefined;
      if (attempt.retries++ < 2) handlePending(attempt, position);
      else {
        pending = undefined;
        if (attempt.proceed) {
          // Even a fragment-only target must reach the server.
          history.replaceState(history.state, '', attempt.url);
        }
        revalidate();
      }
    }, 150);
  }

  function handlePending(attempt, entry) {
    if (entry === attempt.source || (attempt.proceed && entry === attempt.destination)) {
      attempt.correcting = undefined;
    }
    if (attempt.proceed && entry === attempt.destination) {
      pending = undefined;
      revalidate();
      return;
    }
    if (entry !== attempt.source) {
      // Restore the rendered page's address before showing (or keeping) its
      // warning. Repeated Back/Forward must not open a second dialog.
      move(attempt, attempt.source);
      return;
    }
    if (attempt.proceed !== undefined) {
      if (attempt.proceed) move(attempt, attempt.destination);
      else pending = undefined;
      return;
    }
    if (attempt.prompted) return;
    attempt.prompted = true;
    void attempt.confirm().then(accepted => {
      if (pending !== attempt) return;
      attempt.proceed = accepted;
      if (position === attempt.source) handlePending(attempt, position);
    });
  }

  window.addEventListener('popstate', event => {
    const path = window.location.pathname;
    if (path !== scope.slice(0, -1) && !path.startsWith(scope)) return;
    if (binding) event.stopImmediatePropagation();
    const destination = currentEntry(event);
    const source = navigation ? from : position;
    from = undefined;
    if (destination !== undefined) {
      position = destination;
      if (pending) {
        if (!binding) {
          if (pending.proceed && destination === pending.destination) {
            pending = undefined;
            return; // Let Inertia handle the accepted host traversal.
          }
          event.stopImmediatePropagation();
        }
        handlePending(pending, destination);
        return;
      }
      if (source !== undefined && source !== destination) {
        let confirm;
        window.dispatchEvent(new CustomEvent('flint:history-revalidate', {
          detail: {
            destination: binding ? undefined : window.location.href,
            defer: callback => { confirm = callback; },
          },
        }));
        if (confirm) {
          if (!binding) event.stopImmediatePropagation();
          pending = { source, destination, confirm, url: window.location.href, retries: 0 };
          handlePending(pending, destination);
          return;
        }
      }
    }
    pending = undefined;
    if (binding) revalidate();
  }, true);
  if (!binding) return;
  window.addEventListener('pagehide', event => {
    if (event.persisted) concealDocument();
  });
  window.addEventListener('pageshow', event => {
    if (!event.persisted) return;
    event.stopImmediatePropagation();
    concealDocument();
    revalidate();
  }, true);
})();
