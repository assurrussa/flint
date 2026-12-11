import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { pathToFileURL } from 'node:url'

const [module, origin, fixture, target] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(module).href)
const messages = target === 'messages'
const collection = messages ? '/admin/demo-messages' : '/admin/demo-products'
const name = messages ? 'A morning by the coast' : 'Signal Lamp'
const label = messages ? 'Message video' : 'Product video'
const dropHint = process.env.FLINT_TEST_UPLOAD_DROP_HINT === 'true'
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

const browser = await chromium.launch({ args: ['--no-sandbox'] })
const journal = []
const trace = line => journal.push(line)
try {
  const page = await browser.newPage()
  page.setDefaultTimeout(15000)
  page.on('pageerror', error => trace(error.message))
  page.on('response', response => {
    const path = new URL(response.url()).pathname
    if (/(?:upload-live\.js|broadcasting\/auth|tus-status|\/complete|assets\/pusher-)/.test(path)) trace(`${response.status()} ${path}`)
  })
  page.on('requestfailed', request => trace(`request failed: ${new URL(request.url()).pathname}`))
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
  await page.goto(origin + '/admin/login?lang=en')
  await page.getByLabel('Email', { exact: true }).fill('video-owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill(process.env.FLINT_VIDEO_TEST_PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(origin + '/admin')
  await page.goto(origin + collection)
  const row = page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) })
  const edit = await row.getByRole('link', { name: 'Edit' }).getAttribute('href')
  assert.ok(edit)
  await page.goto(origin + edit)
  const payload = JSON.parse(await page.locator('script[data-page="app"]').textContent())
  const { live, statusUrl } = payload.props.tusUploads.video
  assert.ok(live, 'Starter video did not offer private upload hints.')
  assert.match(live.channel, /^flint-upload\.[0-9a-f-]+$/)
  const channelName = 'private-' + live.channel
  const statusPath = new URL(statusUrl, origin).href
  assert.equal(live.authUrl, '/admin/broadcasting/auth')
  const connector = new URL(live.clientUrl, origin)
  assert.equal(connector.pathname, '/vendor/starter/upload-live.js')
  trace('Reading native connector asset')
  const connectorAsset = await page.request.get(connector.href)
  assert.equal(connectorAsset.status(), 200)
  assert.match(await connectorAsset.text(), /connectUploadHints/, 'The built starter asset lost its module export.')
  const subscribed = Promise.withResolvers()
  const published = Promise.withResolvers()
  page.on('websocket', socket => {
    trace('Socket: ' + new URL(socket.url()).pathname)
    socket.on('socketerror', error => trace('Socket error: ' + error))
    socket.on('framesent', ({ payload }) => {
      try { trace('Socket sent: ' + JSON.parse(payload.toString()).event) } catch { /* not JSON */ }
    })
    socket.on('framereceived', ({ payload }) => {
      let envelope
      try { envelope = JSON.parse(payload.toString()) } catch { return }
      trace('Socket received: ' + envelope.event)
      if (envelope.event === 'pusher_internal:subscription_succeeded' && envelope.channel === channelName) subscribed.resolve()
      if (envelope.event === 'UploadUpdated' && envelope.channel === channelName) published.resolve(envelope)
    })
  })

  const input = page.getByLabel(label, { exact: true })
  const field = page.locator('.flint-file-field').filter({ has: input })
  const pending = page.waitForResponse(response => response.url() === statusPath && response.status() === 202)
  const grant = page.waitForResponse(response => new URL(response.url()).pathname === live.authUrl)
  trace('Selecting the video')
  const [pendingResponse, authorization] = await Promise.all([pending, grant, input.setInputFiles(fixture)])
  trace('Pending receipt and channel authorization received')
  assert.equal(pendingResponse.status(), 202)
  await field.getByRole('status').getByText('Finalizing file', { exact: true }).waitFor()
  trace('Finalization status rendered')
  assert.equal(authorization.status(), 200, 'Native private channel authorization failed.')
  await deadline(subscribed.promise, 'Private socket subscription did not complete.')
  const ready = page.waitForResponse(response => response.url() === statusPath && response.status() === 200)
  trace('Private subscription confirmed, releasing worker')
  const release = await page.request.post(origin + '/__flint-video-fixture/release', {
    headers: { 'X-Fixture-Release': releaseToken },
  })
  assert.ok(release.ok(), 'The finalization worker was not released.')
  trace('Worker released, waiting for socket')
  const signal = await deadline(published.promise, 'The finalizer did not publish a socket hint.')
  assert.deepEqual(JSON.parse(signal.data), {}, 'The hint should not carry file data.')
  trace('UploadUpdated received')
  assert.equal((await ready).status(), 200)
  trace('Authoritative receipt ready')
  assert.equal(await page.evaluate(() => (window.__droppedUploadHints || 0) > 0), dropHint)
  await field.getByRole('status').getByText('Uploaded, not yet attached', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await page.waitForURL(origin + collection)
  const link = new URL(edit.replace(/\/edit$/, '') + '/files/video', origin)
  const attached = await page.request.get(link.href)
  assert.ok(attached.ok(), 'The confirmed receipt did not attach the video.')
  assert.deepEqual(await attached.body(), await readFile(fixture))
  console.log(`PASS ${dropHint ? 'missed' : 'delivered'} hint: private socket, authenticated readiness, exact attached bytes.`)
} catch (error) {
  console.error(journal.join('\n'))
  throw error
} finally {
  await browser.close()
}
