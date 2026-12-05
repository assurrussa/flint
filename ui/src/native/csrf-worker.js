const scope = new URL(self.registration.scope);
// Keep ordinary document navigation and the browser's redirect handling.
// The worker handles form POSTs only and holds the attempted form in memory.
self.addEventListener('install', event => event.waitUntil(self.skipWaiting()));
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));

self.addEventListener('fetch', event => {
  const request = event.request;
  if (request.mode !== 'navigate' || request.method !== 'POST') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin || !url.pathname.startsWith(scope.pathname)) return;
  const declaredOrigin = request.headers.get('Origin');
  const site = request.headers.get('Sec-Fetch-Site');
  const sameOrigin = declaredOrigin ? declaredOrigin === url.origin : request.referrer.startsWith(url.origin + '/');
  if (!sameOrigin || (site && site !== 'same-origin')) return;
  const type = request.headers.get('Content-Type')?.split(';', 1)[0];
  if (type !== 'application/x-www-form-urlencoded' && type !== 'multipart/form-data') return;
  event.respondWith(submit(request, type));
});

async function submit(request, type) {
  const form = await request.clone().formData().catch(() => null);
  const binding = form?.get('_flint_session_binding');
  if (typeof binding !== 'string' || !/^[a-f0-9]{64}$/.test(binding)) return fetch(request);

  const returnTo = form.get('_flint_return_to');
  form.delete('_flint_session_binding');
  form.delete('_flint_return_to');
  const body = type === 'multipart/form-data' ? form : new URLSearchParams(form);
  const headers = new Headers(request.headers);
  headers.delete('Content-Type'); // Let Fetch set the matching encoding and boundary.
  headers.set('X-Flint-Session-Binding', binding);

  const send = () => fetch(new Request(request.url, {
    method: 'POST', headers, body, redirect: 'manual', mode: 'same-origin', credentials: 'same-origin',
    signal: request.signal,
  }));
  let response = await send();
  if (response.status === 419 && response.headers.get('X-Flint-CSRF-Mismatch') === '1' &&
      response.headers.get('X-Flint-CSRF-Recovery') === 'same-session') {
    const token = response.headers.get('X-Flint-CSRF-Token');
    if (token) {
      headers.set('X-CSRF-TOKEN', token);
      response = await send();
    }
  }
  if ((response.status === 419 || response.status === 401) &&
      response.headers.get('X-Flint-CSRF-Recovery') === 'session-changed') {
    const login = new URL('login', scope);
    if (typeof returnTo === 'string' && returnTo && returnTo.length <= 2048) login.searchParams.set('return_to', returnTo);
    return Response.redirect(login, 303);
  }
  return response;
}
