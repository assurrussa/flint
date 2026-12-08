const binding = document.querySelector('meta[name="flint-session-binding"]')?.content;
const scope = new URL("./", document.currentScript.src);
const panelPath = (suffix) => new URL(suffix, scope).pathname;
const workerURL = new URL('csrf-worker.js', scope);
const anchor = /^#[a-zA-Z0-9_.~-]{1,128}$/;
// Capture the original return target before the guest Inertia view drops
// non-presentation query parameters from serialized page/history state.
const loginReturnTargets = new URLSearchParams(location.search).getAll('return_to');

// A host that already manages this scope keeps control of its own navigation.
async function startWorker() {
  const existing = await navigator.serviceWorker.getRegistration(scope.href);
  const worker = existing?.active ?? existing?.waiting ?? existing?.installing;
  if (existing && worker?.scriptURL !== workerURL.href) return;
  return existing ?? navigator.serviceWorker.register(workerURL.href, {scope: scope.href});
}

function returnTo() {
  if (location.pathname === panelPath('login')) {
    return loginReturnTargets.length === 1 ? loginReturnTargets[0] : '';
  }
  if (location.pathname === panelPath('auth/account') || !location.pathname.startsWith(panelPath('auth/'))) {
    return location.pathname + location.search + (anchor.test(location.hash) ? location.hash : '');
  }
  return '';
}

// An HTTP redirect from a protected document can leave its anchor on login.
// Pass a normal document anchor to Flint for validation and server-side storage.
if (location.pathname === panelPath('login') && anchor.test(location.hash)) {
  const target = returnTo();
  if (target && !target.includes('#')) {
    const login = new URL(location.href);
    login.hash = '';
    login.searchParams.set('return_to', target + location.hash);
    location.replace(login.href);
  }
}

// Never install an origin-wide worker: the host still owns its pages and API.
if (scope.pathname !== '/' && binding && 'serviceWorker' in navigator) {
  let registration;
  void startWorker().then(result => { registration = result; }).catch(() => {});
  document.addEventListener('submit', event => {
    const form = event.target;
    if (event.defaultPrevented || !(form instanceof HTMLFormElement) || !form.querySelector('input[name="_token"]')) return;
    if (registration?.active?.state !== 'activated') return;
    const submitter = event.submitter;
    const method = submitter?.getAttribute('formmethod') ?? form.method;
    const action = new URL(submitter?.getAttribute('formaction') ?? form.action, document.baseURI);
    if (method.toLowerCase() !== 'post' || action.origin !== scope.origin || !action.pathname.startsWith(scope.pathname)) return;
    const target = returnTo();
    const attach = ({formData}) => {
      if (event.defaultPrevented) return;
      formData.set('_flint_session_binding', binding);
      formData.set('_flint_return_to', target);
    };
    form.addEventListener('formdata', attach, {once: true});
    setTimeout(() => form.removeEventListener('formdata', attach), 0);
  });
}
