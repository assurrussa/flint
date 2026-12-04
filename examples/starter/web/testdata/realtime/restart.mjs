import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { fixtureCSRF, loginFixture } from './fixture-session.mjs';

const [host, socket] = process.argv.slice(2);
const here = (path) => fileURLToPath(new URL(path, import.meta.url));
const browser = await chromium.launch({ headless: true });
const page = await browser.newPage();
const timeout = { timeout: 12000 };
let reads = 0;
let unavailableReads = 0;
let holdNextRead = false;
let heldState;
let releaseRead;
const readReleased = new Promise((resolve) => { releaseRead = resolve; });

async function saveOrder(revision) {
    const response = await page.request.post(host + '/order-state', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
        data: { revision },
    });
    assert.equal(response.status(), 204, await response.text());
}

try {
    const denied = await browser.newPage();
    await loginFixture(denied, host, 'anna');
    const deniedRead = await denied.request.get(host + '/order-state');
    assert.equal(deniedRead.status(), 403, await deniedRead.text());
    const deniedWrite = await denied.request.post(host + '/order-state', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(denied) },
        data: { revision: 'denied' },
    });
    assert.equal(deniedWrite.status(), 403, await deniedWrite.text());
    await denied.close();

    await loginFixture(page, host, 'boris');
    page.on('response', (response) => {
        if (response.url() === host + '/order-state' && response.status() === 503) unavailableReads++;
    });
    await page.route(host + '/order-state', async (route) => {
        reads++;
        if (!holdNextRead) {
            await route.continue();
            return;
        }
        holdNextRead = false;
        const response = await route.fetch(timeout);
        heldState = await response.json();
        await readReleased;
        await route.fulfill({ response });
    });
    await page.addScriptTag({ path: here('node_modules/pusher-js/dist/web/pusher.js') });
    await page.addScriptTag({ path: here('node_modules/laravel-echo/dist/echo.iife.js') });
    await page.evaluate((socket) => {
        const ws = new URL(socket);
        const observed = window.observed = {
            revision: '', snapshots: [], events: [], sockets: [], personalSockets: [], foreignDenials: 0,
        };
        const orderChannel = 'order.42';
        let canRead = false;
        let reading = false;
        let needsRead = false;
        let subscription = 0;
        let activeRead;
        const activeAuthorizations = new Map();
        const initialDelay = 250;
        let retryDelay = initialDelay;

        function stopReading() {
            subscription++;
            canRead = false;
            needsRead = false;
            activeRead?.abort();
        }

        function denyOrder(message) {
            stopReading();
            observed.revision = '';
            observed.readError = message;
        }

        async function refreshOrder() {
            if (!canRead) return;
            needsRead = true;
            if (reading) return;
            reading = true;
            try {
                while (canRead && needsRead) {
                    needsRead = false;
                    const startedFor = subscription;
                    activeRead = new AbortController();
                    try {
                        const response = await fetch('/order-state', { signal: activeRead.signal });
                        if (startedFor !== subscription) continue;
                        if (!response.ok) {
                            const message = `Order read returned HTTP ${response.status}`;
                            if (response.status === 401 || response.status === 403) {
                                denyOrder(message);
                                continue;
                            }
                            if (response.status === 408 || response.status === 429 || response.status >= 500) {
                                throw new Error(message);
                            }
                            observed.readError = message;
                            continue;
                        }
                        const state = await response.json();
                        retryDelay = initialDelay;
                        if (!needsRead && startedFor === subscription) {
                            observed.revision = state.revision;
                            observed.snapshots.push(state.revision);
                            delete observed.readError;
                        }
                    } catch (error) {
                        if (startedFor !== subscription) continue;
                        observed.readError = error.message;
                        needsRead = true;
                        await new Promise((resolve) => setTimeout(resolve, retryDelay));
                        retryDelay = Math.min(retryDelay * 2, 4000);
                    } finally {
                        activeRead = undefined;
                    }
                }
            } finally {
                reading = false;
            }
        }

        async function authorizeChannel({ socketId, channelName }, callback) {
            const key = `${socketId}:${channelName}`;
            activeAuthorizations.get(key)?.abort();
            const attempt = new AbortController();
            activeAuthorizations.set(key, attempt);
            const isCurrent = () => activeAuthorizations.get(key) === attempt && echo.socketId() === socketId;
            let grant = null;
            let failure = null;
            try {
                const csrf = document.querySelector('meta[name="csrf-token"]').content;
                const response = await fetch('/broadcasting/auth', {
                    method: 'POST',
                    headers: { 'X-CSRF-TOKEN': csrf },
                    body: new URLSearchParams({ socket_id: socketId, channel_name: channelName }),
                    signal: attempt.signal,
                });
                if (!isCurrent()) return;
                if (!response.ok) {
                    const message = `Channel authorization returned HTTP ${response.status}`;
                    if (channelName === `presence-${orderChannel}` && (response.status === 401 || response.status === 403)) {
                        denyOrder(message);
                    }
                    throw new Error(message);
                }
                grant = await response.json();
            } catch (error) {
                failure = error;
            }
            if (!isCurrent()) return;
            activeAuthorizations.delete(key);
            callback(failure, grant);
        }

        const echo = window.echo = new window.Echo.default({
            broadcaster: 'reverb', key: 'fixture-key', wsHost: ws.hostname, wsPort: Number(ws.port),
            forceTLS: false, enabledTransports: ['ws'], disableStats: true,
            channelAuthorization: { customHandler: authorizeChannel },
        });
        echo.connector.pusher.connection.bind('state_change', ({ current }) => {
            if (current === 'connected') return;
            stopReading();
            for (const attempt of activeAuthorizations.values()) attempt.abort();
            activeAuthorizations.clear();
        });
        echo.join(orderChannel)
            .subscribed(() => {
                observed.sockets.push(echo.socketId());
                subscription++;
                canRead = true;
                retryDelay = initialDelay;
                void refreshOrder();
            })
            .listen('.OrderChanged', ({ revision }) => {
                if (!canRead) return;
                observed.events.push(revision);
                void refreshOrder();
            });
        echo.private('user.boris').subscribed(() => observed.personalSockets.push(echo.socketId()));
    }, socket);

    await page.waitForFunction(() => window.observed.revision === 'initial' &&
        window.observed.personalSockets.includes(window.echo.socketId()), null, timeout);
    const oldSocket = await page.evaluate(() => window.observed.sockets[0]);
    assert.match(oldSocket, /^\d+\.\d+$/);
    await page.evaluate(() => {
        window.echo.private('user.anna').error(() => window.observed.foreignDenials++);
    });
    await page.waitForFunction(() => window.observed.foreignDenials === 1, null, timeout);
    assert.equal(await page.evaluate(() => window.observed.revision), 'initial');
    const readsBeforeRestart = reads;
    await saveOrder('before-restart');
    await page.waitForFunction(() => window.observed.revision === 'before-restart' &&
        window.observed.personalSockets.includes(window.echo.socketId()) && window.observed.foreignDenials >= 2, null, timeout);
    const newSocket = await page.evaluate(() => window.observed.sockets.at(-1));
    assert.match(newSocket, /^\d+\.\d+$/);
    assert.notEqual(newSocket, oldSocket);
    assert.equal(unavailableReads, 1);
    assert.equal(reads, readsBeforeRestart + 2);
    assert.deepEqual(await page.evaluate(() => window.observed.events), []);

    await saveOrder('after-restart');
    await page.waitForFunction(() => window.observed.events.includes('after-restart') &&
        window.observed.revision === 'after-restart', null, timeout);
    assert.deepEqual(await page.evaluate(() => window.observed.events), ['after-restart']);

    const readsBeforeRace = reads;
    holdNextRead = true;
    await saveOrder('read-started');
    await expect.poll(() => heldState, timeout).toEqual({ revision: 'read-started' });
    await saveOrder('during-read');
    await page.waitForFunction(() => window.observed.events.includes('during-read'), null, timeout);
    assert.equal(reads, readsBeforeRace + 1);
    releaseRead();
    await page.waitForFunction(() => window.observed.revision === 'during-read', null, timeout);
    assert.equal(reads, readsBeforeRace + 2);
    assert.deepEqual(await page.evaluate(() => window.observed.snapshots), [
        'initial', 'before-restart', 'after-restart', 'during-read',
    ]);
    assert.deepEqual(await page.evaluate(() => window.observed.events), ['after-restart', 'read-started', 'during-read']);

    // Log out during a transport outage and refresh the CSRF token for the
    // new anonymous session. Echo must clear the state on channel auth denial.
    const readsBeforeLogout = reads;
    await page.evaluate(() => window.echo.connector.pusher.disconnect());
    const logout = await page.request.post(host + '/logout', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
    });
    assert.equal(logout.status(), 204, await logout.text());
    await page.evaluate(async () => {
        const current = new DOMParser().parseFromString(await (await fetch('/')).text(), 'text/html');
        document.querySelector('meta[name="csrf-token"]').content = current.querySelector('meta[name="csrf-token"]').content;
    });
    const authorizationRejected = page.waitForResponse((response) =>
        response.url() === host + '/broadcasting/auth' && response.status() === 403 &&
        new URLSearchParams(response.request().postData()).get('channel_name') === 'presence-order.42', timeout);
    await page.evaluate(() => window.echo.connector.pusher.connect());
    await authorizationRejected;
    await page.waitForFunction(() => window.observed.revision === '' &&
        window.observed.readError === 'Channel authorization returned HTTP 403', null, timeout);
    assert.equal(reads, readsBeforeLogout);
} catch (error) {
    console.error(await page.evaluate(() => JSON.stringify(window.observed)).catch(() => undefined));
    throw error;
} finally {
    releaseRead();
    await browser.close();
}
