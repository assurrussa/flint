import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { fixtureCSRF, loginFixture, refreshFixtureCSRF } from './fixture-session.mjs';

const [host, socket] = process.argv.slice(2);
const here = (path) => fileURLToPath(new URL(path, import.meta.url));
const ws = new URL(socket);
const socketOptions = {
    broadcaster: 'reverb', key: 'fixture-key', wsHost: ws.hostname,
    wsPort: Number(ws.port), wssPort: Number(ws.port), forceTLS: ws.protocol === 'https:',
    enabledTransports: ['ws'], disableStats: true,
};
const tlsPin = process.env.FLINT_ECHO_TEST_TLS_SPKI;
const browser = await chromium.launch({
    headless: true,
    args: tlsPin ? [`--ignore-certificate-errors-spki-list=${tlsPin}`] : [],
});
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

async function holdNextOrderBody() {
    await page.evaluate(() => {
        const fetchOrder = window.fetch;
        let received;
        let release;
        const ready = new Promise((resolve) => { received = resolve; });
        const held = new Promise((resolve) => { release = resolve; });
        window.fetch = async (resource, options) => {
            if (resource !== '/order-state') return fetchOrder(resource, options);
            window.fetch = fetchOrder;
            const response = await fetchOrder(resource, options);
            const readBody = response.json.bind(response);
            response.json = async () => {
                const body = await readBody();
                received(body);
                await held;
                return body;
            };
            window.orderBody.signal = options.signal;
            return response;
        };
        window.orderBody = { ready, release };
    });
}

async function releaseOrderBody() {
    await page.evaluate(async () => {
        window.orderBody.release();
        // Let the awaiting application process the buffered JSON with the page clock still paused.
        await new Promise((resolve) => {
            const task = new MessageChannel();
            task.port1.onmessage = () => {
                task.port1.close();
                task.port2.close();
                resolve();
            };
            task.port2.postMessage(null);
        });
    });
}

async function testAccountSwitch() {
    const tab = await browser.newPage();
    const connections = [];
    tab.on('websocket', (connection) => connections.push(connection));
    await loginFixture(tab, host, 'anna');
    await tab.addScriptTag({ path: here('node_modules/pusher-js/dist/web/pusher.js') });
    await tab.addScriptTag({ path: here('node_modules/laravel-echo/dist/echo.iife.js') });
    await tab.evaluate((options) => {
        const state = window.accountSwitch = { sockets: {}, personal: [], markers: [], denied: false };
        window.connectPersonal = (user) => {
            state.publicReady = false;
            const echo = window.echo = new window.Echo.default(options);
            echo.private('user.' + user)
                .subscribed(() => { state.sockets[user] = echo.socketId(); })
                .listen('.Fixture', ({ id }) => state.personal.push([user, id]));
            echo.channel('public').subscribed(() => { state.publicReady = true; })
                .listen('.Fixture', ({ id }) => state.markers.push(id));
        };
        window.connectPersonal('anna');
    }, socketOptions);
    await tab.waitForFunction(() => window.accountSwitch.sockets.anna, null, timeout);
    const annaSocket = connections.at(-1);
    assert.ok(annaSocket && !annaSocket.isClosed(), 'Anna should have an active socket before logout');
    const publish = async (channel, id) => {
        const response = await tab.request.post(host + '/publish?' + new URLSearchParams({ channel, id }));
        assert.equal(response.status(), 204, await response.text());
    };
    await publish('anna', 'anna-before-logout');
    await tab.waitForFunction(() => window.accountSwitch.personal.length === 1, null, timeout);

    const logout = await tab.request.post(host + '/logout', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(tab) },
    });
    assert.equal(logout.status(), 204, await logout.text());
    await tab.evaluate(() => window.echo.disconnect());
    await expect.poll(() => annaSocket.isClosed(), timeout).toBe(true);
    assert.equal(await (await tab.request.get(host + '/whoami')).json(), '');
    await refreshFixtureCSRF(tab);
    await loginFixture(tab, host, 'boris', { inPlace: true });
    assert.equal(await (await tab.request.get(host + '/whoami')).json(), 'boris');
    await tab.evaluate(() => {
        window.connectPersonal('boris');
        window.echo.private('user.anna').error(() => { window.accountSwitch.denied = true; });
    });
    await tab.waitForFunction(() => window.accountSwitch.publicReady &&
        window.accountSwitch.sockets.boris && window.accountSwitch.denied, null, timeout);
    const sockets = await tab.evaluate(() => window.accountSwitch.sockets);
    assert.match(sockets.anna, /^\d+\.\d+$/);
    assert.match(sockets.boris, /^\d+\.\d+$/);
    assert.notEqual(sockets.boris, sockets.anna);

    await publish('anna', 'anna-after-switch');
    await publish('boris', 'boris-after-switch');
    await publish('public', 'account-switch-barrier');
    await tab.waitForFunction(() => window.accountSwitch.markers.includes('account-switch-barrier'), null, timeout);
    assert.deepEqual(await tab.evaluate(() => window.accountSwitch.personal), [
        ['anna', 'anna-before-logout'], ['boris', 'boris-after-switch'],
    ]);
    await tab.close();
}

try {
    await testAccountSwitch();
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

    await page.clock.install();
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
    await page.evaluate((socketOptions) => {
        const observed = window.observed = {
            revision: '', snapshots: [], events: [], sockets: [], personalSockets: [], personalEvents: [],
            foreignDenials: 0, orderRefusals: [],
        };
        const orderChannel = 'order.42';
        const orderName = `presence-${orderChannel}`;
        let transportGeneration = 0;
        let orderGrant;
        let orderSubscription;
        const activeAuthorizations = new Map();
        const initialDelay = 250;

        function stopReading() {
            const subscription = orderSubscription;
            orderSubscription = undefined;
            subscription?.controller.abort();
        }

        function denyOrder(message) {
            stopReading();
            orderGrant = undefined;
            observed.revision = '';
            observed.readError = message;
        }

        function isCurrentTransport(attempt) {
            // On an unexpected close, pusher-js abandons the connection before changing state or socket_id.
            return attempt.transport && attempt.transport === manager.connection && attempt.generation === transportGeneration;
        }

        function isCurrentOrder(attempt) {
            return attempt && isCurrentTransport(attempt) && pusher.channel(orderName) === attempt.channel;
        }

        function waitForReadRetry(delay, signal) {
            return new Promise((resolve) => {
                const timer = setTimeout(finish, delay);
                function finish() {
                    clearTimeout(timer);
                    signal.removeEventListener('abort', finish);
                    resolve();
                }
                signal.addEventListener('abort', finish, { once: true });
            });
        }

        async function refreshOrder() {
            const subscription = orderSubscription;
            const isCurrent = () => orderSubscription === subscription && isCurrentOrder(subscription);
            if (!isCurrent()) return;
            subscription.needsRead = true;
            if (subscription.reading) return;
            subscription.reading = true;
            const { signal } = subscription.controller;
            try {
                while (subscription.needsRead && isCurrent()) {
                    subscription.needsRead = false;
                    try {
                        const response = await fetch('/order-state', { signal });
                        if (!isCurrent()) continue;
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
                        if (!isCurrent()) continue;
                        subscription.retryDelay = initialDelay;
                        if (!subscription.needsRead) {
                            observed.revision = state.revision;
                            observed.snapshots.push(state.revision);
                            delete observed.readError;
                        }
                    } catch (error) {
                        if (!isCurrent()) continue;
                        observed.readError = error.message;
                        subscription.needsRead = true;
                        const delay = subscription.retryDelay;
                        subscription.retryDelay = Math.min(delay * 2, 4000);
                        await waitForReadRetry(delay, signal);
                    }
                }
            } finally {
                subscription.reading = false;
            }
        }

        async function authorizeChannel({ socketId, channelName }, callback) {
            const attempt = { transport: manager.connection, generation: transportGeneration, channel: pusher.channel(channelName) };
            if (attempt.transport?.id !== socketId) return;
            activeAuthorizations.get(channelName)?.abort();
            const authorization = new AbortController();
            activeAuthorizations.set(channelName, authorization);
            const isCurrent = () => activeAuthorizations.get(channelName) === authorization &&
                isCurrentTransport(attempt) && pusher.channel(channelName) === attempt.channel;
            let grant = null;
            let failure = null;
            let status;
            try {
                const csrf = document.querySelector('meta[name="csrf-token"]').content;
                const response = await fetch('/broadcasting/auth', {
                    method: 'POST',
                    headers: { 'X-CSRF-TOKEN': csrf },
                    body: new URLSearchParams({ socket_id: socketId, channel_name: channelName }),
                    signal: authorization.signal,
                });
                status = response.status;
                if (!response.ok) throw new Error(`Channel authorization returned HTTP ${status}`);
                if (isCurrent()) grant = await response.json();
            } catch (error) {
                failure = error;
            }
            const current = isCurrent();
            if (activeAuthorizations.get(channelName) === authorization) activeAuthorizations.delete(channelName);
            if (!current) return;
            if (channelName === orderName) {
                if (status === 401 || status === 403) denyOrder(failure.message);
                if (failure === null) orderGrant = attempt;
            }
            callback(failure, grant);
        }

        const echo = window.echo = new window.Echo.default({
            ...socketOptions,
            channelAuthorization: { customHandler: authorizeChannel },
        });
        const pusher = echo.connector.pusher;
        const manager = pusher.connection;
        function stopTransportWork() {
            transportGeneration++;
            stopReading();
            orderGrant = undefined;
            for (const attempt of activeAuthorizations.values()) attempt.abort();
            activeAuthorizations.clear();
        }
        manager.bind('connecting_in', stopTransportWork);
        manager.bind('state_change', ({ current }) => {
            if (current !== 'connected') stopTransportWork();
        });
        function joinOrder() {
            const order = echo.join(orderChannel);
            function onSubscribed() {
                if (orderGrant?.channel !== order.subscription || !isCurrentOrder(orderGrant)) return;
                observed.sockets.push(echo.socketId());
                stopReading();
                orderSubscription = {
                    ...orderGrant,
                    controller: new AbortController(),
                    needsRead: false,
                    reading: false,
                    retryDelay: initialDelay,
                };
                void refreshOrder();
            }
            function onChanged({ revision }) {
                if (orderSubscription?.channel !== order.subscription || !isCurrentOrder(orderSubscription)) return;
                observed.events.push(revision);
                void refreshOrder();
            }
            function onError(error) {
                if (error?.type !== 'SubscriptionRefused' || error.status !== 4300 ||
                    orderGrant?.channel !== order.subscription || !isCurrentOrder(orderGrant)) return;
                observed.orderRefusals.push(error);
                denyOrder('Order subscription refused by the gateway');
            }
            order.listen('.pusher:subscription_succeeded', onSubscribed)
                .listen('.OrderChanged', onChanged)
                .listen('.pusher:subscription_error', onError);
            return () => {
                // Pusher can reuse a pending channel and its authorization on the next join.
                order.stopListening('.pusher:subscription_succeeded', onSubscribed)
                    .stopListening('.OrderChanged', onChanged)
                    .stopListening('.pusher:subscription_error', onError);
                stopReading();
                echo.leave(orderChannel);
            };
        }
        let leaveOrder = joinOrder();
        window.rejoinOrder = () => {
            leaveOrder();
            leaveOrder = joinOrder();
        };
        echo.private('user.boris')
            .subscribed(() => observed.personalSockets.push(echo.socketId()))
            .listen('.Fixture', ({ id }) => observed.personalEvents.push(id));
    }, socketOptions);

    await page.waitForFunction(() => window.observed.revision === 'initial' &&
        window.observed.personalSockets.includes(window.echo.socketId()), null, timeout);
    const oldSocket = await page.evaluate(() => window.observed.sockets[0]);
    assert.match(oldSocket, /^\d+\.\d+$/);
    await page.evaluate(() => {
        window.echo.private('user.anna').error(() => window.observed.foreignDenials++);
    });
    await page.waitForFunction(() => window.observed.foreignDenials === 1, null, timeout);
    assert.equal(await page.evaluate(() => window.observed.revision), 'initial');

    await holdNextOrderBody();
    await saveOrder('before-close');
    assert.deepEqual(await page.evaluate(() => window.orderBody.ready), { revision: 'before-close' });
    const readsBeforeRestart = reads;
    await page.evaluate(() => {
        const manager = window.echo.connector.pusher.connection;
        window.closeGap = new Promise((resolve) => {
            manager.bind('connecting_in', function observeClose() {
                manager.unbind('connecting_in', observeClose);
                resolve({ state: manager.state, connected: manager.connection !== null, socketId: manager.socket_id });
            });
        });
    });
    // Pause the reconnect timer while the real gateway process exits and closes its socket.
    await page.clock.pauseAt(new Date(Date.now() + 5000));
    await saveOrder('before-restart');
    assert.deepEqual(await page.evaluate(() => window.closeGap), {
        state: 'connected', connected: false, socketId: oldSocket,
    });
    await releaseOrderBody();
    assert.deepEqual(await page.evaluate(() => ({
        aborted: window.orderBody.signal.aborted,
        state: window.echo.connector.pusher.connection.state,
        revision: window.observed.revision,
        snapshots: window.observed.snapshots,
    })), { aborted: true, state: 'connected', revision: 'initial', snapshots: ['initial'] });
    await page.clock.resume();
    await page.waitForFunction(() => window.observed.revision === 'before-restart' &&
        window.observed.personalSockets.includes(window.echo.socketId()) && window.observed.foreignDenials >= 2, null, timeout);
    const newSocket = await page.evaluate(() => window.observed.sockets.at(-1));
    assert.match(newSocket, /^\d+\.\d+$/);
    assert.notEqual(newSocket, oldSocket);
    assert.equal(unavailableReads, 1);
    assert.equal(reads, readsBeforeRestart + 2);
    assert.deepEqual(await page.evaluate(() => window.observed.events), ['before-close']);

    await saveOrder('after-restart');
    await page.waitForFunction(() => window.observed.events.includes('after-restart') &&
        window.observed.revision === 'after-restart', null, timeout);
    assert.deepEqual(await page.evaluate(() => window.observed.events), ['before-close', 'after-restart']);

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
    assert.deepEqual(await page.evaluate(() => window.observed.events), ['before-close', 'after-restart', 'read-started', 'during-read']);

    const readsBeforeRejoin = reads;
    const beforeRejoin = await page.evaluate(() => ({
        subscriptions: window.observed.sockets.length,
        snapshots: window.observed.snapshots.length,
    }));
    await holdNextOrderBody();
    await saveOrder('before-rejoin');
    assert.deepEqual(await page.evaluate(() => window.orderBody.ready), { revision: 'before-rejoin' });
    await page.evaluate(() => {
        window.rejoinOrder();
        window.rejoinOrder();
    });
    await page.waitForFunction((subscriptions) => window.observed.sockets.length > subscriptions,
        beforeRejoin.subscriptions, timeout);
    assert.equal(await page.evaluate(() => window.observed.sockets.length), beforeRejoin.subscriptions + 1);
    await page.waitForFunction(() => window.observed.revision === 'before-rejoin', null, timeout);
    await releaseOrderBody();
    assert.deepEqual(await page.evaluate((snapshots) => ({
        snapshots: window.observed.snapshots.slice(snapshots),
        aborted: window.orderBody.signal.aborted,
        socket: window.echo.socketId(),
    }), beforeRejoin.snapshots), { snapshots: ['before-rejoin'], aborted: true, socket: newSocket });
    assert.equal(reads, readsBeforeRejoin + 2);

    await saveOrder('after-rejoin');
    await page.waitForFunction(() => window.observed.revision === 'after-rejoin', null, timeout);
    assert.equal(await page.evaluate(() => window.observed.events.filter((revision) => revision === 'after-rejoin').length), 1);
    assert.equal(reads, readsBeforeRejoin + 3);
    const personalAfterRejoin = await page.request.post(host + '/publish?channel=boris&id=after-order-rejoin');
    assert.equal(personalAfterRejoin.status(), 204, await personalAfterRejoin.text());
    await page.waitForFunction(() => window.observed.personalEvents.includes('after-order-rejoin'), null, timeout);
    assert.equal(await page.evaluate(() => window.echo.socketId()), newSocket);

    await holdNextOrderBody();
    await saveOrder('before-refusal');
    assert.deepEqual(await page.evaluate(() => window.orderBody.ready), { revision: 'before-refusal' });
    assert.equal(await page.evaluate(() => window.observed.revision), 'after-rejoin');
    const readsBeforeRefusal = reads;
    const armed = await page.request.post(host + '/refuse-order-subscription', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
    });
    assert.equal(armed.status(), 204, await armed.text());
    const authorizationAllowed = page.waitForResponse((response) =>
        response.url() === host + '/broadcasting/auth' && response.status() === 200 &&
        new URLSearchParams(response.request().postData()).get('channel_name') === 'presence-order.42', timeout);
    await page.evaluate(() => window.rejoinOrder());
    await authorizationAllowed;
    await page.waitForFunction(() => window.observed.orderRefusals.length === 1, null, timeout);
    await releaseOrderBody();
    assert.deepEqual(await page.evaluate(() => ({
        socket: window.echo.socketId(),
        personalSubscribed: window.echo.connector.pusher.channel('private-user.boris').subscribed,
        aborted: window.orderBody.signal.aborted,
        revision: window.observed.revision,
        error: window.observed.readError,
    })), { socket: newSocket, personalSubscribed: true, aborted: true, revision: '', error: 'Order subscription refused by the gateway' });
    assert.equal(reads, readsBeforeRefusal);
    const personal = await page.request.post(host + '/publish?channel=boris&id=after-order-refusal');
    assert.equal(personal.status(), 204, await personal.text());
    await page.waitForFunction(() => window.observed.personalEvents.includes('after-order-refusal'), null, timeout);
    assert.equal(await page.evaluate(() => window.echo.socketId()), newSocket);

    await page.evaluate(() => {
        const pusher = window.echo.connector.pusher;
        pusher.disconnect();
        pusher.connect();
    });
    await page.waitForFunction(() => window.observed.revision === 'before-refusal' &&
        window.observed.personalSockets.includes(window.echo.socketId()), null, timeout);

    // Log out during a transport outage and refresh the CSRF token for the
    // new anonymous session. Echo must clear the state on channel auth denial.
    const readsBeforeLogout = reads;
    await page.evaluate(() => window.echo.connector.pusher.disconnect());
    const logout = await page.request.post(host + '/logout', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
    });
    assert.equal(logout.status(), 204, await logout.text());
    await refreshFixtureCSRF(page);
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
