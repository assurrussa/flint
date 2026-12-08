import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { fixtureCSRF, loginFixture } from './fixture-session.mjs';

const [host, socket, revokeHost, mode, revocationWindow] = process.argv.slice(2);
const here = (path) => fileURLToPath(new URL(path, import.meta.url));
const tlsPin = process.env.FLINT_ECHO_TEST_TLS_SPKI;
const browser = await chromium.launch({
    headless: true,
    args: tlsPin ? [`--ignore-certificate-errors-spki-list=${tlsPin}`] : [],
});
const boris = await browser.newPage();
const anna1 = await browser.newPage();
const anna2 = await browser.newPage();
const timeout = { timeout: 12000 };
const signalsDisabled = mode === 'lease-only' || mode === 'lease-only-retry';
const trace = [];
const borisConnections = [];
boris.on('websocket', (connection) => borisConnections.push(new URL(connection.url())));
anna1.on('response', (response) => {
    if (response.url().endsWith('/broadcasting/auth')) {
        trace.push(['auth HTTP', response.status(), response.request().postData()]);
    }
});
anna1.on('websocket', (connection) => {
    const record = (direction) => ({ payload }) => {
        if (typeof payload !== 'string') return;
        const { event, channel, data } = JSON.parse(payload);
        trace.push([direction, event, channel ?? data?.channel]);
    };
    connection.on('framesent', record('send'));
    connection.on('framereceived', record('receive'));
    connection.on('close', () => trace.push(['closed']));
});
try {
    const expectedCounts = [1, 2, 2];
    for (const [index, page] of [boris, anna1, anna2].entries()) {
        const user = index === 0 ? 'boris' : 'anna';
        await loginFixture(page, host, user);
        await page.addScriptTag({ path: here('node_modules/pusher-js/dist/web/pusher.js') });
        await page.addScriptTag({ path: here('node_modules/laravel-echo/dist/echo.iife.js') });
        await page.evaluate(({ socket, user }) => {
            const ws = new URL(socket);
            window.observed = { here: null, joined: [], left: [], events: [], errors: [], ready: new Set() };
            window.echo = new window.Echo.default({
                broadcaster: 'reverb',
                key: 'fixture-key',
                wsHost: ws.hostname,
                wsPort: Number(ws.port),
                wssPort: Number(ws.port),
                forceTLS: ws.protocol === 'https:',
                enabledTransports: ['ws'],
                disableStats: true,
                authEndpoint: '/broadcasting/auth',
            });
            window.echo.join('order.42')
                .here((members) => { window.observed.here = members; })
                .joining((member) => window.observed.joined.push(member))
                .leaving((member) => window.observed.left.push(member))
                .listen('.Fixture', (message) => window.observed.events.push(['order', message]))
                .error((error) => window.observed.errors.push(error));
            window.echo.channel('public').subscribed(() => window.observed.ready.add('public'))
                .listen('.Fixture', (message) => window.observed.events.push(['public', message]));
            window.echo.private('user.' + user).subscribed(() => window.observed.ready.add('private'))
                .listen('.Fixture', (message) => window.observed.events.push(['private', message]));
            if (user === 'anna') {
                window.echo.private('user.boris').error(() => { window.observed.foreignDenied = true; });
            }
        }, { socket, user });
        await page.waitForFunction((count) => window.observed.here?.length === count &&
            window.observed.ready.size === 2, expectedCounts[index], timeout);
    }
    if (mode === 'retry' || mode === 'lease-only-retry') {
        assert.equal(borisConnections.length, 2, 'Echo should automatically reconnect after the one transient gateway failure');
    }
    const socketURL = new URL(socket);
    if (socketURL.protocol === 'https:') {
        const connection = borisConnections.at(-1);
        assert.equal(connection.protocol, 'wss:');
        assert.equal(connection.host, socketURL.host);
    }
    await boris.waitForFunction(() => window.observed.joined.length === 1, null, timeout);
    await anna1.waitForFunction(() => window.observed.foreignDenied === true, null, timeout);
    const publish = async (channel, id, headers) => {
        const response = await fetch(host + '/publish?' + new URLSearchParams({ channel, id }), { method: 'POST', headers });
        assert.equal(response.status, 204, await response.text());
    };
    const socketID = await anna1.evaluate(() => window.echo.socketId());
    assert.match(socketID, /^\d+\.\d+$/);
    await publish('public', 'except-anna1', { 'X-Socket-ID': socketID });
    await publish('public', 'exclusion-barrier');
    for (const page of [boris, anna1, anna2]) {
        await page.waitForFunction(() => window.observed.events.some(([kind, msg]) =>
            kind === 'public' && msg.id === 'exclusion-barrier'), null, timeout);
        assert.equal(await page.evaluate(() => window.observed.events.some(([kind, msg]) =>
            kind === 'public' && msg.id === 'except-anna1')), page !== anna1);
    }
    await publish('order', 'initial');
    await anna1.waitForFunction(() => window.observed.events.some(([kind, msg]) =>
        kind === 'order' && msg.id === 'initial'), null, timeout);
    const revokeStarted = performance.now();
    const response = await fetch(revokeHost + '/revoke', { method: 'POST' });
    assert.equal(response.status, 204);
    const maxDelay = Number(revocationWindow);
    // The presence channel stays quiet while the fallback renews its lease.
    await boris.waitForFunction(() => window.observed.left.length >= 1, null,
        mode === 'lease' || signalsDisabled ? { timeout: maxDelay } : timeout);
    assert.ok(performance.now() - revokeStarted < maxDelay, 'presence removal exceeded the configured window');
    await publish('order', 'after');
    await publish('public', 'barrier');
    await publish('anna', 'personal');
    await boris.waitForFunction(() => window.observed.events.some(([kind, msg]) =>
        kind === 'order' && msg.id === 'after'), null, timeout);
    for (const page of [anna1, anna2]) {
        await page.waitForFunction(() => window.observed.events.some(([kind, msg]) =>
            kind === 'private' && msg.id === 'personal'), null, timeout);
        const evidence = await page.evaluate(() => ({
            events: window.observed.events,
            subscribed: window.echo.connector.pusher.channel('presence-order.42').subscribed,
            members: window.echo.connector.pusher.channel('presence-order.42').members.count,
        }));
        assert.equal(evidence.subscribed, true);
        assert.equal(evidence.members, 2);
        assert.equal(evidence.events.some(([kind, msg]) => kind === 'order' && msg.id === 'after'), false);
    }
    assert.deepEqual(await boris.evaluate(() => [window.observed.joined.length, window.observed.left.length]), [1, 1]);
    await expect.poll(async () => (await (await fetch(host + '/generation')).json()), timeout).toBeGreaterThanOrEqual(2);
    await anna1.evaluate(() => {
        window.observed.errors = [];
        window.echo.connector.pusher.disconnect();
        window.echo.connector.pusher.connect();
    });
    await anna1.waitForFunction(() => window.observed.errors.length > 0, null, timeout);
    assert.equal(await anna1.evaluate(() =>
        window.echo.connector.pusher.channel('presence-order.42').subscribed), false);
    await anna1.waitForFunction(() =>
        window.echo.connector.pusher.channel('private-user.anna').subscribed, null, timeout);
    const csrfRejected = await anna1.request.post(revokeHost + '/logout');
    assert.equal(csrfRejected.status(), 403);
    assert.equal(csrfRejected.headers()['x-csrf-error'], 'token-mismatch');
    const loggedOutSocket = await anna1.evaluate(() => window.echo.socketId());
    const logoutStarted = performance.now();
    const logout = await anna1.request.post(revokeHost + '/logout', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(anna1) },
    });
    assert.equal(logout.status(), 204, await logout.text());
    assert.equal(await (await anna1.request.get(host + '/whoami')).json(), '');
    assert.equal(await (await anna2.request.get(host + '/whoami')).json(), 'anna');
    let probe = 0;
    async function loggedOutSocketReceivedProbe() {
        const id = `after-session-revoked-${++probe}`;
        const barrier = `after-session-barrier-${probe}`;
        await publish('anna', id);
        await publish('public', barrier);
        await anna2.waitForFunction((id) => window.observed.events.some(([kind, msg]) =>
            kind === 'private' && msg.id === id), id, timeout);
        await anna1.waitForFunction((barrier) => window.observed.events.some(([kind, msg]) =>
            kind === 'public' && msg.id === barrier), barrier, timeout);
        assert.equal(await anna1.evaluate(() => window.echo.socketId()), loggedOutSocket);
        return anna1.evaluate((id) => window.observed.events.some(([kind, msg]) =>
            kind === 'private' && msg.id === id), id);
    }
    if (signalsDisabled) {
        const remaining = Math.max(1, maxDelay - (performance.now() - logoutStarted));
        await expect.poll(loggedOutSocketReceivedProbe, { timeout: remaining, intervals: [250, 500, 1000] }).toBe(false);
        assert.ok(performance.now() - logoutStarted < maxDelay, 'session revocation exceeded the configured window');
    }
    assert.equal(await loggedOutSocketReceivedProbe(), false);
} catch (error) {
    console.error(JSON.stringify(trace));
    throw error;
} finally {
    await browser.close();
}
