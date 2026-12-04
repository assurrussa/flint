import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { chromium, expect } from '@playwright/test';

const [host, socket] = process.argv.slice(2);
const here = (path) => fileURLToPath(new URL(path, import.meta.url));
const browser = await chromium.launch({ headless: true });
const page = await browser.newPage();
const timeout = { timeout: 12000 };
const headers = { 'X-Test-Session': 'boris-0' };
let reads = 0;
let holdNextRead = false;
let heldState;
let releaseRead;
const readReleased = new Promise((resolve) => { releaseRead = resolve; });

async function saveOrder(revision) {
    const response = await fetch(host + '/order-state', {
        method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' },
        body: JSON.stringify({ revision }),
    });
    assert.equal(response.status, 204, await response.text());
}

try {
    const deniedHeaders = { 'X-Test-Session': 'anna-0' };
    const deniedRead = await fetch(host + '/order-state', { headers: deniedHeaders });
    assert.equal(deniedRead.status, 403, await deniedRead.text());
    const deniedWrite = await fetch(host + '/order-state', {
        method: 'POST', headers: { ...deniedHeaders, 'Content-Type': 'application/json' },
        body: JSON.stringify({ revision: 'denied' }),
    });
    assert.equal(deniedWrite.status, 403, await deniedWrite.text());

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
    await page.goto(host);
    await page.addScriptTag({ path: here('node_modules/pusher-js/dist/web/pusher.js') });
    await page.addScriptTag({ path: here('node_modules/laravel-echo/dist/echo.iife.js') });
    await page.evaluate(({ socket, headers }) => {
        const ws = new URL(socket);
        const observed = window.observed = { revision: '', snapshots: [], events: [], sockets: [] };
        let reading = false;
        let needsRead = false;

        async function refreshOrder() {
            needsRead = true;
            if (reading) return;
            reading = true;
            try {
                while (needsRead) {
                    needsRead = false;
                    try {
                        const response = await fetch('/order-state', { headers });
                        if (!response.ok) throw new Error(`Order read returned HTTP ${response.status}`);
                        const state = await response.json();
                        if (!needsRead) {
                            observed.revision = state.revision;
                            observed.snapshots.push(state.revision);
                            delete observed.readError;
                        }
                    } catch (error) {
                        observed.readError = error.message;
                    }
                }
            } finally {
                reading = false;
            }
        }

        const echo = new window.Echo.default({
            broadcaster: 'reverb', key: 'fixture-key', wsHost: ws.hostname, wsPort: Number(ws.port),
            forceTLS: false, enabledTransports: ['ws'], disableStats: true,
            authEndpoint: '/broadcasting/auth', auth: { headers },
        });
        echo.join('order.42')
            .subscribed(() => {
                observed.sockets.push(echo.socketId());
                void refreshOrder();
            })
            .listen('.OrderChanged', ({ revision }) => {
                observed.events.push(revision);
                void refreshOrder();
            });
    }, { socket, headers });

    await page.waitForFunction(() => window.observed.revision === 'initial', null, timeout);
    const oldSocket = await page.evaluate(() => window.observed.sockets[0]);
    assert.match(oldSocket, /^\d+\.\d+$/);
    await saveOrder('before-restart');
    await page.waitForFunction(() => window.observed.revision === 'before-restart', null, timeout);
    const newSocket = await page.evaluate(() => window.observed.sockets.at(-1));
    assert.match(newSocket, /^\d+\.\d+$/);
    assert.notEqual(newSocket, oldSocket);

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
} catch (error) {
    console.error(await page.evaluate(() => JSON.stringify(window.observed)).catch(() => undefined));
    throw error;
} finally {
    releaseRead();
    await browser.close();
}
