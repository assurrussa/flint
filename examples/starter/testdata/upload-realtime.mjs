import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { pathToFileURL } from 'node:url'

const [module, origin, fixture, target, mode] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(module).href)
const messages = target === 'messages'
const collection = messages ? '/admin/demo-messages' : '/admin/demo-products'
const name = messages ? 'A morning by the coast' : 'Signal Lamp'
const label = messages ? 'Message video' : 'Product video'
const gateway = process.env.FLINT_TEST_UPLOAD_GATEWAY_URL || origin
const modes = gateway === origin
  ? ['delivered', 'lost-hint', 'rejected-auth']
  : ['delivered', 'lost-hint', 'revoked', 'revoked-control', 'foreign-denied', 'socket-offline']
assert.ok(messages ? mode === 'picker' : modes.includes(mode), 'Unexpected upload scenario: ' + mode)
const dropHint = mode === 'lost-hint'
const rejectAuth = mode === 'rejected-auth'
const foreign = mode === 'foreign-denied'
const offline = mode === 'socket-offline'
const keepSession = mode === 'revoked-control'
const revoke = mode === 'revoked' || keepSession
const releaseToken = process.env.FLINT_TEST_UPLOAD_RELEASE_TOKEN
assert.ok(releaseToken, 'The isolated worker release fixture is required.')

async function deadline(promise, label) {
  let timeout
  try {
    return await Promise.race([
      promise,
      new Promise((_, reject) => { timeout = setTimeout(() => reject(new Error(label)), 15000) }),
    ])
  } finally { clearTimeout(timeout) }
}

async function checkPicker(page, payload) {
  const upload = Object.values(payload.props.richTextUploads)[0]
  const choices = new URL(upload.choicesUrl, origin).href
  const connector = new URL(upload.video.live.clientUrl, origin)
  const trigger = page.getByRole('button', { name: 'Insert video', exact: true })
  const dialog = page.getByRole('dialog', { name: 'Insert video', exact: true })
  const updates = dialog.locator('[data-upload-updates]')

  await trigger.click()
  await dialog.getByText('WebSocket connected', { exact: true }).waitFor()
  await page.route(choices, route => route.fulfill({ status: 401 }))
  await dialog.getByText('Your session expired. Sign in again before retrying.', { exact: true }).waitFor()
  assert.equal(await updates.count(), 0, 'The expired picker still claims to receive updates.')
  await page.unroute(choices)
  await page.reload()

  // A host can still use the connector contract that only sent invalidation hints.
  const native = new URL(connector)
  native.searchParams.set('compatibility-fixture', 'true')
  await page.route(connector.href, route => route.fulfill({
    contentType: 'text/javascript',
    body: `import { connectUploadHints as connect } from ${JSON.stringify(native.href)}
      export function connectUploadHints({ report, ...options }) { return connect(options) }`,
  }))
  const grant = page.waitForResponse(response => new URL(response.url()).pathname === upload.video.live.authUrl)
  await trigger.click()
  assert.equal((await grant).status(), 200)
  await dialog.getByText('Checking status over HTTP', { exact: true }).waitFor()
  console.log('PASS picker: cleared connection status on expiry and legacy connector stayed on HTTP status.')
}

const browser = await chromium.launch({ args: ['--no-sandbox'] })
const journal = []
const blocked = Promise.withResolvers()
const trace = line => journal.push(line)
try {
  const context = await browser.newContext()
  const page = await context.newPage()
  page.setDefaultTimeout(15000)
  page.on('pageerror', error => trace(error.message))
  page.on('response', response => {
    const path = new URL(response.url()).pathname
    if (/(?:upload-live\.js|broadcasting\/auth|tus-status|\/complete|assets\/pusher-)/.test(path)) trace(`${response.status()} ${path}`)
  })
  page.on('requestfailed', request => trace(`request failed: ${new URL(request.url()).pathname}`))
  if (offline) {
    // Install the route before navigation so it covers every connection attempt.
    await page.routeWebSocket(url => url.host === new URL(gateway).host && url.pathname.startsWith('/app/'),
      async socket => {
        await socket.close({ code: 1001, reason: 'gateway unavailable' })
        blocked.resolve(new URL(socket.url()))
      })
  }
  if (dropHint) {
    await page.addInitScript(() => {
      const NativeWebSocket = window.WebSocket
      window.WebSocket = class extends NativeWebSocket {
        constructor(...args) {
          super(...args)
          this.addEventListener('message', event => {
            try {
              if (JSON.parse(event.data).event === 'UploadUpdated') {
                window.__droppedUploadHints = (window.__droppedUploadHints || 0) + 1
                event.stopImmediatePropagation()
              }
            } catch { /* ignore transport frames that are not event JSON */ }
          })
        }
      }
    })
  }
  if (revoke) {
    await page.addInitScript(gatewayHost => {
      const NativeWebSocket = window.WebSocket
      window.WebSocket = class extends NativeWebSocket {
        constructor(...args) {
          super(...args)
          const endpoint = new URL(this.url)
          if (endpoint.host !== gatewayHost || !endpoint.pathname.startsWith('/app/')) return
          // Keep a reference to the original connection, not a reconnect.
          if (window.__uploadRevocationSocket) return
          window.__uploadRevocationSocket = this
        }
      }
    }, new URL(gateway).host)
  }
  await signIn(page, 'video-owner@example.test')
  await page.goto(origin + collection)
  const row = page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) })
  const edit = await row.getByRole('link', { name: 'Edit' }).getAttribute('href')
  assert.ok(edit)
  await page.goto(origin + edit)
  const payload = JSON.parse(await page.locator('script[data-page="app"]').textContent())
  if (messages) await checkPicker(page, payload)
  else await checkFileUpload(page, payload, edit)
} catch (error) {
  console.error(journal.join('\n'))
  throw error
} finally {
  await browser.close()
}

async function signIn(page, email) {
  await page.goto(origin + '/admin/login?lang=en')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(process.env.FLINT_VIDEO_TEST_PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(origin + '/admin')
}

async function checkForeignChannel(edit, authURL, ownerChannel) {
  const other = await browser.newContext()
  try {
    const page = await other.newPage()
    page.setDefaultTimeout(15000)
    await signIn(page, 'other-video-owner@example.test')
    await page.goto(origin + edit)
    const grant = page.waitForResponse(response => response.url() === authURL)
    await page.getByLabel(label, { exact: true }).setInputFiles(fixture)
    const own = await grant
    assert.equal(own.status(), 200, 'The second user must be able to authorize their own channel.')
    await page.getByText('WebSocket connected', { exact: true }).waitFor()
    const request = own.request()
    const params = new URLSearchParams(request.postData())
    assert.match(params.get('socket_id'), /^\d+\.\d+$/)
    assert.match(params.get('channel_name'), /^private-flint-upload\./)
    assert.notEqual(params.get('channel_name'), ownerChannel)
    // The UI rejects mismatched channel names locally. Call the real auth
    // endpoint on the second user's open socket with only the channel changed.
    const headers = Object.fromEntries(Object.entries(request.headers()).filter(([name]) =>
      ['content-type', 'accept', 'x-csrf-token', 'x-xsrf-token', 'x-flint-session-binding', 'x-requested-with'].includes(name)))
    const authorize = () => page.request.post(authURL, { headers, data: params.toString(), maxRedirects: 0 })
    assert.equal((await authorize()).status(), 200, 'The control request must authorize the second user.')
    params.set('channel_name', ownerChannel)
    const denied = await authorize()
    assert.equal(denied.status(), 403, 'The second user obtained access to the owner channel.')
    assert.notEqual(denied.headers()['x-csrf-error'], 'token-mismatch')
    console.log('PASS the second user subscribed to their own channel and received HTTP 403 for the owner channel.')
  } finally { await other.close() }
}

async function checkFileUpload(page, payload, edit) {
  const { live, statusUrl } = payload.props.tusUploads.video
  assert.ok(live, 'Starter video did not offer private upload hints.')
  assert.match(live.channel, /^flint-upload\.[0-9a-f-]+$/)
  const channelName = 'private-' + live.channel
  const statusPath = new URL(statusUrl, origin).href
  assert.equal(live.authUrl, '/admin/broadcasting/auth')
  if (gateway !== origin) {
    const privatePath = '/_gowebsocket/v1/apps/starter/authorize'
    assert.equal((await page.request.post(origin + privatePath, { data: {} })).status(), 401)
    assert.equal((await page.request.get(new URL('/app/' + live.key, origin).href)).status(), 404)
  }
  if (rejectAuth) await page.route(new URL(live.authUrl, origin).href, route => route.fulfill({ status: 403 }))
  const connector = new URL(live.clientUrl, origin)
  assert.equal(connector.pathname, '/vendor/starter/upload-live.js')
  trace('Reading native connector asset')
  const connectorAsset = await page.request.get(connector.href)
  assert.equal(connectorAsset.status(), 200)
  assert.match(await connectorAsset.text(), /connectUploadHints/, 'The built starter asset lost its module export.')
  const subscribed = Promise.withResolvers()
  const published = Promise.withResolvers()
  const pong = Promise.withResolvers()
  const httpOnly = rejectAuth || offline
  // A ready receipt closes the connector. A poll can win the race with the
  // post-commit notification, including a poll started before worker release.
  // Pass through the real responses, holding only the final one in tests
  // that require a frame on the original socket.
  if (!httpOnly && !revoke) {
    await page.route(statusPath, async route => {
      const response = await route.fetch({ maxRedirects: 0 })
      if (response.status() === 200) await published.promise
      await route.fulfill({ response })
    })
  }
  let probeSocket
  let unsubscribed = false
  let awaitingPong = false
  let uploadHints = 0
  const socketOrigins = new Set()
  page.on('websocket', socket => {
    const endpoint = new URL(socket.url())
    socketOrigins.add(endpoint.host)
    trace('Socket: ' + endpoint.host + endpoint.pathname)
    socket.on('socketerror', error => trace('Socket error: ' + error))
    socket.on('framesent', ({ payload }) => {
      let frame
      try { frame = JSON.parse(payload.toString()) } catch { return }
      trace('Socket sent: ' + frame.event)
      if (socket === probeSocket && frame.event === 'pusher:unsubscribe' && frame.data?.channel === channelName) {
        unsubscribed = true
      }
    })
    socket.on('framereceived', ({ payload }) => {
      let envelope
      try { envelope = JSON.parse(payload.toString()) } catch { return }
      trace('Socket received: ' + envelope.event)
      if (envelope.event === 'pusher_internal:subscription_succeeded' && envelope.channel === channelName) {
        probeSocket ??= socket
        subscribed.resolve()
      }
      if (envelope.event === 'pusher:pong' && socket === probeSocket && awaitingPong) pong.resolve()
      if (envelope.event === 'UploadUpdated' && envelope.channel === channelName) {
        uploadHints++
        if (socket === probeSocket) published.resolve(envelope)
      }
    })
  })

  let authorizations = 0
  if (offline) {
    page.on('request', request => {
      if (new URL(request.url()).pathname === live.authUrl) authorizations++
    })
  }

  const input = page.getByLabel(label, { exact: true })
  const field = page.locator('.flint-file-field').filter({ has: input })
  const pending = page.waitForResponse(response => response.url() === statusPath && response.status() === 202)
  const attempt = offline
    ? deadline(blocked.promise, 'The browser never attempted the external WebSocket.')
    : page.waitForResponse(response => new URL(response.url()).pathname === live.authUrl)
  trace('Selecting the video')
  const [pendingResponse, transport] = await Promise.all([pending, attempt, input.setInputFiles(fixture)])
  trace('Pending receipt and transport attempt observed')
  assert.equal(pendingResponse.status(), 202)
  const finalizing = field.getByRole('status').getByText('Finalizing file', { exact: true })
  await finalizing.waitFor()
  trace('Finalization status rendered')
  if (offline) {
    assert.equal(transport.pathname, '/app/' + live.key)
    socketOrigins.add(transport.host)
  } else {
    assert.equal(transport.status(), rejectAuth ? 403 : 200, 'Unexpected private channel authorization result.')
  }
  if (!httpOnly) await deadline(subscribed.promise, 'Private socket subscription did not complete.')
  const updates = field.getByText(httpOnly ? 'Checking status over HTTP' : 'WebSocket connected', { exact: true })
  // A disconnected Pusher client may keep retrying for its full connection timeout.
  await updates.waitFor(offline ? { timeout: 30000 } : {})
  assert.deepEqual([...socketOrigins], [new URL(gateway).host], 'Browser used a different gateway than configured.')
  if (foreign) await checkForeignChannel(edit, new URL(live.authUrl, origin).href, channelName)
  if (revoke) {
    // Keep this tab polling the already observed pending response, so HTTP
    // expiry cannot make the page close the socket and hide failed revocation.
    const original = pendingResponse.request()
    const headers = Object.fromEntries(Object.entries(original.headers()).filter(([name]) =>
      ['content-type', 'accept', 'x-csrf-token', 'x-xsrf-token'].includes(name)))
    const readReceipt = () => page.request.post(statusPath, { headers, data: original.postData(), maxRedirects: 0 })
    // APIRequestContext returns an APIResponse that route.fulfill can replay.
    const held = await readReceipt()
    assert.equal(held.status(), 202)
    const replayedPoll = page.waitForResponse(response =>
      response.url() === statusPath && response.headers()['x-flint-fixture-replay'] === 'pending')
    await page.route(statusPath, route => route.fulfill({
      response: held,
      headers: { ...held.headers(), 'x-flint-fixture-replay': 'pending' },
    }))
    assert.equal((await replayedPoll).status(), 202, 'The held receipt must still be pending.')
    await finalizing.waitFor()
    const publish = async () => {
      const response = await page.request.post(origin + '/__flint-video-fixture/publish-hint', {
        headers: { 'X-Fixture-Release': releaseToken },
        data: new URLSearchParams({ channel: live.channel }).toString(),
      })
      assert.equal(response.status(), 204, 'The standalone gateway did not accept the fixture hint.')
    }
    assert.equal(uploadHints, 0, 'An upload hint arrived before the first fixture publication.')
    await publish()
    await deadline(published.promise, 'The original subscription did not receive the pre-logout hint.')
    assert.equal(uploadHints, 1)
    const logout = await page.context().newPage()
    try {
      await logout.goto(origin + '/admin')
      await logout.locator('.flint-account summary').click()
      assert.equal(await page.evaluate(() => window.__uploadRevocationSocket?.readyState === WebSocket.OPEN), true,
        'The original socket must still be open immediately before signing out.')
      if (keepSession) {
        assert.equal((await readReceipt()).status(), 202, 'Negative control requires a live session and pending receipt.')
      } else {
        await logout.getByRole('button', { name: 'Sign out' }).click()
        await logout.waitForURL(origin + '/admin/login')
        const response = await readReceipt()
        assert.ok([302, 303, 401, 403, 419].includes(response.status()),
          `An expired session must not read upload status (HTTP ${response.status()}).`)
      }
      await publish()
      // The fixture waits for queued checks to drain. The same socket's pong
      // follows any in-flight write on the gateway's single writer.
      awaitingPong = true
      await page.evaluate(() => window.__uploadRevocationSocket.send(JSON.stringify({ event: 'pusher:ping', data: {} })))
      await deadline(pong.promise, 'The original gateway connection did not answer ping after logout.')
      assert.equal(await page.evaluate(() => window.__uploadRevocationSocket?.readyState === WebSocket.OPEN), true,
        'The original socket closed; a disconnected client cannot prove revocation.')
      await finalizing.waitFor()
      assert.equal(unsubscribed, false, 'A local unsubscribe cannot prove server-side revocation.')
      assert.equal(uploadHints, 1, 'The gateway delivered a private hint after logout.')
      assert.ok(!keepSession, 'Negative control failed to exercise delivery of the second hint.')
      console.log('PASS external gateway withheld the private hint after native logout; the original socket stayed open and the HTTP receipt was denied.')
      return
    } finally { await logout.close() }
  }
  async function releaseWorker() {
    trace('Transport confirmed, releasing worker')
    if (!httpOnly) assert.equal(uploadHints, 0, 'An upload hint arrived before worker release.')
    const release = await page.request.post(origin + '/__flint-video-fixture/release', {
      headers: { 'X-Fixture-Release': releaseToken },
    })
    assert.ok(release.ok(), 'The finalization worker was not released.')
    if (httpOnly) return
    trace('Worker released, waiting for socket')
    const signal = await deadline(published.promise, 'The finalizer did not publish a socket hint.')
    assert.deepEqual(JSON.parse(signal.data), {}, 'The hint should not carry file data.')
    trace('UploadUpdated received')
  }
  await Promise.all([
    page.waitForResponse(response => response.url() === statusPath && response.status() === 200, { timeout: 30000 }),
    releaseWorker(),
  ])
  trace('Authoritative receipt ready')
  if (offline) {
    assert.equal(authorizations, 0, 'A blocked WebSocket must not authorize a channel.')
    assert.equal(probeSocket, undefined)
    assert.equal(uploadHints, 0)
    console.log('PASS WebSocket attempts blocked, upload receipt completed over HTTP.')
  }
  assert.equal(await page.evaluate(() => (window.__droppedUploadHints || 0) > 0), dropHint)
  await field.getByRole('status').getByText('Uploaded, not yet attached', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Save all changes', exact: true }).click()
  await page.waitForURL(origin + collection)
  const link = new URL(edit.replace(/\/edit$/, '') + '/files/video', origin)
  const attached = await page.request.get(link.href)
  assert.ok(attached.ok(), 'The confirmed receipt did not attach the video.')
  assert.deepEqual(await attached.body(), await readFile(fixture))
  console.log(`PASS ${offline ? 'offline socket' : rejectAuth ? 'rejected subscription' : dropHint ? 'missed hint' : 'delivered hint'}: indicated transport, authenticated readiness, exact attached bytes.`)
}
