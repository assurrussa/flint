import Echo from 'laravel-echo';
import Pusher from 'pusher-js';

const page = document.querySelector('#category-live');
const status = document.querySelector('#category-status');
const state = document.querySelector('#category-state');
const name = document.querySelector('#category-name');
const revision = document.querySelector('#category-revision');
const reconnect = document.querySelector('#category-reconnect');
const csrf = document.querySelector('meta[name="csrf-token"]').content;
const channel = 'category.' + page.dataset.category;
const pollInterval = 5000;
const requestTimeout = 8000;
const minRetry = 250;
const maxRetry = 4000;

const pusher = new Pusher(page.dataset.appKey, {
  cluster: 'mt1',
  wsHost: location.hostname,
  wsPort: Number(location.port || '80'),
  wssPort: Number(location.port || '443'),
  forceTLS: location.protocol === 'https:',
  enabledTransports: ['ws', 'wss'],
  disableStats: true,
  channelAuthorization: { customHandler: authorize },
});
const echo = new Echo({ broadcaster: 'reverb', client: pusher });
const manager = pusher.connection;
let authorization;
let grant;
let subscription;
let authRetry;
let authDelay = minRetry;
let blocked = false;
let recovery;

function showStatus(message, action) {
  status.textContent = message;
  recovery = action;
  reconnect.hidden = !action;
  reconnect.textContent = action === reloadPage ? 'Reload page' : 'Reconnect';
}

function clearRecord() {
  state.hidden = true;
  name.textContent = '';
  revision.textContent = '';
}

function stopReading() {
  const current = subscription;
  subscription = undefined;
  if (current) {
    clearTimeout(current.timer);
    current.controller.abort();
  }
  clearRecord();
}

function stopTransportWork() {
  authorization?.abort();
  authorization = undefined;
  grant = undefined;
  clearTimeout(authRetry);
  stopReading();
  if (!blocked) showStatus('Reconnecting…');
}

function restartTransport() {
  blocked = false;
  stopTransportWork();
  echo.disconnect();
  pusher.connect();
}

function reloadPage() {
  location.reload();
}

function denyAccess(sessionExpired = false) {
  blocked = true;
  grant = undefined;
  stopReading();
  if (sessionExpired) {
    showStatus('Session expired. Reload the page.', reloadPage);
  } else {
    showStatus('Access denied', restartTransport);
  }
}

function isCurrentTransport(transport) {
  return transport && manager.state === 'connected' && manager.connection === transport;
}

async function authorize({ socketId, channelName }, complete) {
  const transport = manager.connection;
  if (!isCurrentTransport(transport) || transport.id !== socketId) return;
  authorization?.abort();
  const request = new AbortController();
  authorization = request;
  const isCurrent = () => authorization === request && isCurrentTransport(transport);
  let token;
  let failure;
  let code;
  let csrfRejected = false;
  try {
    const response = await fetch('/broadcasting/auth', {
      method: 'POST',
      headers: { 'X-CSRF-TOKEN': csrf, Accept: 'application/json' },
      body: new URLSearchParams({ socket_id: socketId, channel_name: channelName }),
      signal: AbortSignal.any([request.signal, AbortSignal.timeout(requestTimeout)]),
    });
    code = response.status;
    csrfRejected = code === 403 && response.headers.get('X-CSRF-Error') === 'token-mismatch';
    if (!response.ok) throw new Error('Channel authorization failed');
    token = await response.json();
  } catch (error) {
    failure = error;
  }
  if (!isCurrent()) return;
  authorization = undefined;
  if (!failure) {
    grant = transport;
  } else if (csrfRejected) {
    denyAccess(true);
  } else if (code === 401 || code === 403) {
    denyAccess();
  } else {
    showStatus('Unable to subscribe. Retrying…');
    authRetry = setTimeout(() => {
      if (isCurrentTransport(transport)) restartTransport();
    }, authDelay);
    authDelay = Math.min(authDelay * 2, maxRetry);
  }
  complete(failure || null, token);
}

function isCurrentSubscription(current) {
  return current && subscription === current && isCurrentTransport(current.transport);
}

async function refresh(current) {
  if (!isCurrentSubscription(current)) return;
  clearTimeout(current.timer);
  if (current.reading) {
    current.dirty = true;
    return;
  }
  current.reading = true;
  let delay = pollInterval;
  try {
    const response = await fetch(page.dataset.stateUrl, {
      cache: 'no-store',
      headers: { Accept: 'application/json' },
      signal: AbortSignal.any([current.controller.signal, AbortSignal.timeout(requestTimeout)]),
    });
    if (!isCurrentSubscription(current)) return;
    if ([401, 403, 404].includes(response.status)) {
      denyAccess();
      return;
    }
    if (!response.ok) throw new Error('Category read failed');
    const record = await response.json();
    if (!isCurrentSubscription(current)) return;
    current.retry = minRetry;
    if (!current.dirty) {
      name.textContent = record.name;
      revision.textContent = record.revision;
      state.hidden = false;
      showStatus('Online');
    }
  } catch (error) {
    if (!isCurrentSubscription(current)) return;
    clearRecord();
    showStatus('Unable to read category. Retrying…');
    delay = current.retry;
    current.retry = Math.min(current.retry * 2, maxRetry);
  } finally {
    current.reading = false;
    if (isCurrentSubscription(current)) {
      const refreshDelay = current.dirty && delay === pollInterval ? 0 : delay;
      current.dirty = false;
      current.timer = setTimeout(() => void refresh(current), refreshDelay);
    }
  }
}

manager.bind('connecting_in', stopTransportWork);
manager.bind('state_change', ({ current }) => {
  if (current !== 'connected') stopTransportWork();
});
echo.private(channel)
  .subscribed(() => {
    if (!isCurrentTransport(grant)) return;
    blocked = false;
    authDelay = minRetry;
    stopReading();
    subscription = { transport: grant, controller: new AbortController(), retry: minRetry };
    void refresh(subscription);
  })
  .listen('.CategoryUpdated', () => void refresh(subscription))
  .error((error) => {
    if (error?.status === 4300 && isCurrentTransport(grant)) denyAccess();
  });

reconnect.addEventListener('click', () => recovery?.());
window.addEventListener('pagehide', () => echo.disconnect());
window.addEventListener('pageshow', ({ persisted }) => {
  if (persisted) restartTransport();
});
