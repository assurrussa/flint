import { execFile, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdir, mkdtemp, readFile, rm, symlink, writeFile } from 'node:fs/promises';
import { get } from 'node:https';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { expect, test } from '@playwright/test';
import { signIn } from './tests/support.js';

const exec = promisify(execFile);
const starterDir = fileURLToPath(new URL('..', import.meta.url));
const channel = 'private-category.1';
const livePage = '/categories/1/live';
const statePath = livePage + '/state';
const editorEmail = 'editor@example.test';
const leaseExpiryWait = 6000;

test('starter delivers private category updates, revokes access and reconnects through WSS', async ({ browser }, info) => {
  const directory = await mkdtemp(join(tmpdir(), 'flint-pilot-'));
  let app;
  let proxy;
  const contexts = [];
  const problems = [];
  try {
    const [appPort, tlsPort] = await freePorts();
    const origin = 'https://127.0.0.1:' + tlsPort;
    const database = join(directory, 'starter.sqlite');
    const bin = join(directory, 'starter');
    // Migrate and seed only the temporary database. Laravel also reads a
    // .env file from its application root, so keep that root isolated.
    await mkdir(join(directory, 'web'));
    await symlink(join(starterDir, 'web', 'dist'), join(directory, 'web', 'dist'));
    const env = {
      APP_BASE_PATH: directory,
      APP_ENV: 'local',
      APP_KEY: 'base64:' + randomBytes(32).toString('base64'),
      APP_URL: origin,
      TRUSTED_PROXIES: '127.0.0.1',
      BCRYPT_ROUNDS: '4',
      DATABASE_URL: 'sqlite:' + database,
      SESSION_DRIVER: 'database',
      FLINT_REALTIME: 'true',
      FLINT_INDEPENDENT_AUTH: 'false',
      FLINT_TEST_AUDIT_FAILURE: 'true',
      FLINT_TEST_LEGACY_POLICIES: 'false',
      FLINT_CLIENT: 'react',
      FLINT_CLIENT_DIR: '',
      REVERB_APP_SECRET: randomBytes(24).toString('hex'),
      LOG_LEVEL: 'error',
    };
    const options = { cwd: directory, env };
    await exec('go', ['build', '-o', bin, '.'], { cwd: starterDir });
    await exec(bin, ['migrate', '--force'], options);
    await exec(bin, ['db:seed', '--force'], options);
    await makeProxyConfig(directory, appPort, tlsPort);
    const ca = await readFile(join(directory, 'cert.pem'));
    app = start(bin, ['serve', '--host=127.0.0.1', '--port=' + appPort], options);
    proxy = startProxy(directory);
    await expect.poll(() => httpsStatus(origin + '/login', ca), { timeout: 15_000 }).toBe(200);

    for (let i = 0; i < 2; i++) {
      contexts.push(await browser.newContext({ baseURL: origin, ignoreHTTPSErrors: true }));
    }
    const [admin, editor] = await Promise.all(contexts.map(context => context.newPage()));
    for (const [index, page] of [admin, editor].entries()) {
      page.on('pageerror', error => problems.push('Tab ' + (index + 1) + ': ' + error.message));
      page.on('requestfailed', request => {
        const address = new URL(request.url());
        problems.push('Tab ' + (index + 1) + ': ' + address.origin + address.pathname + ' ' + request.failure()?.errorText);
      });
      page.on('response', response => {
        const address = new URL(response.url());
        if (response.status() >= 400 || response.request().isNavigationRequest()) {
          problems.push('Tab ' + (index + 1) + ': ' + response.status() + ' ' + address.origin + address.pathname);
        }
      });
    }
    const adminWire = watchSockets(admin, origin);
    const editorWire = watchSockets(editor, origin);
    await Promise.all([signIn(admin), signIn(editor, editorEmail)]);
    await Promise.all([admin.goto(livePage), editor.goto(livePage)]);
    await expectCategory(admin, 'Office');
    await expectCategory(editor, 'Office');
    await expect.poll(adminWire.subscriptions).toBe(1);
    await expect.poll(editorWire.subscriptions).toBe(1);
    const firstAdminSocket = adminWire.connections[0];
    const firstEditorSocket = editorWire.connections[0];
    expect((await admin.request.get('/categories/3/live/state')).status()).toBe(403);

    const beforeRollback = await (await admin.request.get(statePath)).json();
    await saveCategory(admin, 'Rollback example', 500);
    expect(await (await admin.request.get(statePath)).json()).toEqual(beforeRollback);
    // The next successful publication is an ordering barrier for both tabs.
    await saveCategory(admin, 'Office live update');
    await expect.poll(adminWire.updates).toBe(1);
    await expect.poll(editorWire.updates).toBe(1);
    await expectCategory(admin, 'Office live update');
    await expectCategory(editor, 'Office live update');
    await expectStateReadDoesNotTouchEditorSession(editor, database);

    // Hold the editor's periodic UI read so the original socket stays online.
    // This makes the delivery check exercise the gateway's own lease expiry.
    let releasePoll;
    const pendingPoll = new Promise(resolve => { releasePoll = resolve; });
    const stateRead = '**' + statePath;
    const holdRead = async route => {
      await pendingPoll;
      await route.continue();
    };
    await editor.route(stateRead, holdRead);
    try {
      await setEditorAccess(database, false);
      expect((await editor.request.get(statePath)).status()).toBe(403);
      await delay(leaseExpiryWait);
      expect(firstEditorSocket.isClosed()).toBe(false);
      await saveCategory(admin, 'Office after revocation');
      await expectCategory(admin, 'Office after revocation');
      await expect.poll(adminWire.updates).toBe(2);
      await delay(500);
      expect(firstEditorSocket.isClosed()).toBe(false);
      expect(editorWire.updates()).toBe(1);
    } finally {
      releasePoll();
    }
    await expect(editor.getByRole('status')).toHaveText('Access denied');
    await expect(editor.locator('#category-state')).toBeHidden();

    // Restart the actual TLS proxy to terminate an established upgraded socket.
    const editorDenied = authorizationResponse(editor);
    await proxy.stop();
    await expect.poll(() => firstAdminSocket.isClosed()).toBe(true);
    await expect.poll(() => firstEditorSocket.isClosed()).toBe(true);
    proxy = startProxy(directory);
    await expect.poll(() => httpsStatus(origin + '/login', ca)).toBe(200);
    await expect.poll(adminWire.subscriptions).toBe(2);
    await expectCategory(admin, 'Office after revocation');
    expect(adminWire.connections.filter(socket => !socket.isClosed())).toHaveLength(1);

    expect((await editorDenied).status()).toBe(403);
    await expect(editor.getByRole('status')).toHaveText('Access denied');
    expect(editorWire.connections.length).toBeGreaterThan(1);
    expect(editorWire.subscriptions()).toBe(1);
    await setEditorAccess(database, true);
    await editor.route('**/broadcasting/auth', route => route.fulfill({ status: 403, headers: { 'X-CSRF-Error': 'token-mismatch' } }), { times: 1 });
    await retrySubscription(editor, 403);
    await expect(editor.getByRole('status')).toHaveText('Session expired. Reload the page.');
    const editorReloaded = authorizationResponse(editor);
    await editor.getByRole('button', { name: 'Reload page' }).click();
    expect((await editorReloaded).status()).toBe(200);
    await expect.poll(editorWire.subscriptions).toBe(2);
    await expectCategory(editor, 'Office after revocation');
    expect(editorWire.updates()).toBe(1);
  } catch (error) {
    await info.attach('starter.log', { body: app?.output() ?? '', contentType: 'text/plain' });
    await info.attach('nginx.log', { body: proxy?.output() ?? '', contentType: 'text/plain' });
    await info.attach('browser.log', { body: problems.join('\n'), contentType: 'text/plain' });
    throw error;
  } finally {
    await Promise.allSettled(contexts.map(context => context.close()));
    await Promise.all([proxy?.stop(), app?.stop()]);
    await rm(directory, { recursive: true, force: true });
  }
});

function watchSockets(page, origin) {
  const connections = [];
  const frames = [];
  page.on('websocket', socket => {
    const url = new URL(socket.url());
    expect(url.protocol).toBe('wss:');
    expect(url.host).toBe(new URL(origin).host);
    expect(url.pathname).toMatch(/^\/app\//);
    connections.push(socket);
    socket.on('framereceived', ({ payload }) => {
      const frame = JSON.parse(payload.toString());
      if (frame.channel === channel) frames.push(frame);
    });
  });
  return {
    connections,
    subscriptions: () => frames.filter(frame => frame.event === 'pusher_internal:subscription_succeeded').length,
    updates: () => frames.filter(frame => frame.event === 'CategoryUpdated').length,
  };
}

async function expectCategory(page, name) {
  await expect(page.getByRole('status')).toHaveText('Online');
  await expect(page.locator('#category-name')).toHaveText(name);
  await expect(page.locator('#category-name')).toBeVisible();
}

async function saveCategory(page, name, status = 200) {
  const current = await page.request.get(statePath);
  expect(current.ok()).toBe(true);
  const { revision } = await current.json();
  const csrf = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const saved = await page.request.patch('/admin/categories/1', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    data: { values: { name }, revision: String(revision) },
  });
  expect(saved.status(), await saved.text()).toBe(status);
}

async function setEditorAccess(database, allowed) {
  await runSQLite(database, "UPDATE users SET admin = " + Number(allowed) + " WHERE email = 'editor@example.test'");
}

async function expectStateReadDoesNotTouchEditorSession(editor, database) {
  const sessionFilter = " WHERE user_id = (SELECT id FROM users WHERE email = 'editor@example.test')";
  const activityQuery = 'SELECT last_activity FROM sessions' + sessionFilter;
  await runSQLite(database, "UPDATE sessions SET last_activity = datetime('now', '-5 minutes')" + sessionFilter);
  const before = (await runSQLite(database, activityQuery)).stdout.trim();
  expect(before).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);

  const state = await editor.request.get(statePath);
  expect(state.status()).toBe(200);
  expect(state.headers()['set-cookie']).toBeUndefined();
  expect((await runSQLite(database, activityQuery)).stdout.trim()).toBe(before);
}

function runSQLite(database, query) {
  return exec('sqlite3', ['-batch', '-cmd', '.timeout 5000', database, query]);
}

async function retrySubscription(page, status) {
  const response = authorizationResponse(page);
  await page.getByRole('button', { name: 'Reconnect' }).click();
  expect((await response).status()).toBe(status);
}

function authorizationResponse(page) {
  return page.waitForResponse(res => new URL(res.url()).pathname === '/broadcasting/auth');
}

async function freePorts() {
  const servers = [createServer(), createServer()];
  try {
    return await Promise.all(servers.map(server => new Promise((resolve, reject) => {
      server.once('error', reject);
      server.listen(0, '127.0.0.1', () => resolve(server.address().port));
    })));
  } finally {
    await Promise.all(servers.map(server => new Promise(resolve => server.close(resolve))));
  }
}

async function makeProxyConfig(directory, appPort, tlsPort) {
  await mkdir(join(directory, 'logs'));
  await exec('openssl', [
    'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-subj', '/CN=127.0.0.1',
    '-addext', 'subjectAltName=IP:127.0.0.1', '-keyout', 'key.pem', '-out', 'cert.pem',
  ], { cwd: directory });
  await writeFile(join(directory, 'nginx.conf'), `
daemon off;
master_process off;
error_log stderr;
pid nginx.pid;
events {}
http {
  access_log off;
  client_body_temp_path body;
  proxy_temp_path proxy;
  fastcgi_temp_path fastcgi;
  uwsgi_temp_path uwsgi;
  scgi_temp_path scgi;
  map $http_upgrade $connection_upgrade {
    default upgrade;
    '' close;
  }
  server {
    listen 127.0.0.1:${tlsPort} ssl;
    ssl_certificate cert.pem;
    ssl_certificate_key key.pem;
    location / {
      proxy_pass http://127.0.0.1:${appPort};
      proxy_http_version 1.1;
      proxy_set_header Host $http_host;
      proxy_set_header X-Forwarded-Host $http_host;
      proxy_set_header X-Forwarded-Proto $scheme;
      proxy_set_header X-Forwarded-For $remote_addr;
      proxy_set_header Upgrade $http_upgrade;
      proxy_set_header Connection $connection_upgrade;
      proxy_read_timeout 180s;
    }
  }
}
`);
}

function startProxy(directory) {
  return start('nginx', ['-p', directory + '/', '-c', 'nginx.conf']);
}

function httpsStatus(url, ca) {
  return new Promise(resolve => {
    const request = get(url, { ca, timeout: 1_000 }, response => {
      response.resume();
      resolve(response.statusCode);
    });
    request.on('error', () => resolve(0));
    request.on('timeout', () => request.destroy());
  });
}

function start(command, args, options) {
  const child = spawn(command, args, options);
  let output = '';
  const record = chunk => { output = (output + chunk).slice(-16000); };
  child.stdout.on('data', record);
  child.stderr.on('data', record);
  const done = new Promise(resolve => {
    child.once('close', resolve);
    child.once('error', error => {
      record(error.message);
      resolve();
    });
  });
  return {
    output: () => output,
    async stop() {
      child.kill('SIGTERM');
      const kill = setTimeout(() => child.kill('SIGKILL'), 3_000);
      try {
        await done;
      } finally {
        clearTimeout(kill);
      }
    },
  };
}
