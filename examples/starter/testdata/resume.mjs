import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { pathToFileURL } from 'node:url'

const [module, origin, fixture, target] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(module).href)
const message = target === 'messages'
const seller = target === 'sellers'
const collection = seller ? '/admin/demo-sellers' : message ? '/admin/demo-messages' : '/admin/demo-products'
const uploadPath = '/admin/media/tus'
const fieldKey = seller ? 'clip' : 'video'
const photoEnabled = !seller && !message && process.env.FLINT_TEST_STARTER_VIDEO_NO_PHOTOS !== 'true'
const videoLabel = seller ? 'Seller clip' : message ? 'Message video' : 'Product video'
const saveLabel = seller || message ? 'Save' : 'Save all changes'
const saveLabelRU = seller || message ? 'Сохранить' : 'Сохранить все изменения'
const owner = 'video-owner@example.test'
const password = process.env.FLINT_VIDEO_TEST_PASSWORD
const captures = process.env.FLINT_FILE_FIELD_CAPTURE_DIR
const client = process.env.FLINT_FILE_FIELD_CAPTURE_CLIENT
const crossTarget = process.env.FLINT_VIDEO_TEST_CROSS_TARGET === 'true'
// Desk Mat and the seeded post are both the first record in their own table.
const recordLabel = seller ? 'Northwind Works' : message ? 'A morning by the coast' : (crossTarget ? 'Desk Mat' : 'Signal Lamp')
const restartToken = process.env.FLINT_VIDEO_TEST_RESTART_TOKEN
const legacyResume = process.env.FLINT_VIDEO_TEST_LEGACY_RESUME === 'true'
const browserContext = { ignoreHTTPSErrors: !!restartToken }
const photo = {
  name: 'product.png',
  mimeType: 'image/png',
  buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGN4mKwMAAOQAWh0JLU4AAAAAElFTkSuQmCC', 'base64'),
}

async function login(page, email = owner) {
  await page.goto(origin + '/admin/login?lang=en')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(origin + '/admin')
}

const browser = await chromium.launch({ args: ['--no-sandbox'] })
try {
  const page = await browser.newPage({ ...browserContext, viewport: { width: 390, height: 844 } })
  await login(page)
  await page.goto(origin + '/admin/queues')
  const snapshots = page.getByRole('region', { name: 'Queue snapshots' })
  const uploadWorker = snapshots.getByRole('row').filter({ hasText: 'Upload finalization' })
  if (await uploadWorker.getByRole('cell').first().textContent() !== 'Outbox' ||
      await uploadWorker.getByRole('cell').nth(2).textContent() !== '0' ||
      await uploadWorker.getByRole('cell').nth(3).textContent() !== '0' ||
      await snapshots.getByText('Outbox (demo fixture)').count() !== 0) {
    throw new Error('Queues did not show the live, empty Outbox worker')
  }
  if (process.env.FLINT_TEST_LIVE_QUEUE_SCREENSHOT) await snapshots.screenshot({path: process.env.FLINT_TEST_LIVE_QUEUE_SCREENSHOT})
  await page.goto(origin + collection)
  const row = page.getByRole('row').filter({ has: page.getByText(recordLabel, { exact: true }) })
  const edit = await row.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href')
  assert.ok(edit)
  await page.goto(origin + edit)
  const input = page.getByLabel(videoLabel, { exact: true })
  const fileField = page.locator('.flint-file-field').filter({ has: input })
  await fileField.getByText('Choose file', { exact: true }).waitFor()
  await fileField.getByText(seller ? 'MP4 · Up to 2 MiB' : 'MP4 · Up to 100 MiB', { exact: true }).waitFor()
  assert.match(await input.getAttribute('aria-describedby'), /-file-hint/)
  await input.setInputFiles({ name: 'empty.mp4', mimeType: 'video/mp4', buffer: Buffer.alloc(0) })
  await fileField.getByRole('status').getByText('Upload failed').waitFor()
  await fileField.getByText('empty.mp4', { exact: true }).waitFor()
  await fileField.getByRole('button', { name: 'Retry upload' }).waitFor()
  if (captures) await fileField.screenshot({ path: join(captures, `${client}-${target}-error.png`) })
  await fileField.getByRole('button', { name: 'Clear selection' }).click()
  assert.ok(await input.evaluate(element => element === document.activeElement && element.files.length === 0))
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content')
  if (seller) {
    const { props } = JSON.parse(await page.locator('script[data-page="app"]').textContent())
    const metadata = { ...props.tusUploads.clip.metadata, filename: 'too-big.mp4' }
    const encoded = Object.entries(metadata).map(([key, value]) => key + ' ' + Buffer.from(value).toString('base64')).join(',')
    const oversized = await page.request.post(origin + uploadPath, {
      headers: { 'X-CSRF-TOKEN': token, 'Tus-Resumable': '1.0.0', 'Upload-Length': String((2 << 20) + 1), 'Upload-Metadata': encoded },
    })
    assert.equal(oversized.status(), 413, 'Server did not enforce the seller field limit before creating a session.')
    assert.equal(oversized.headers().location, undefined)
  }
  let committedOffset, uploadURL, routeFailure
  let creates = 0
  let resolveCut
  const cut = new Promise(resolve => { resolveCut = resolve })
  page.on('request', req => {
    if (req.method() === 'POST' && req.url() === origin + uploadPath) creates++
  })
  const interrupt = async route => {
    if (route.request().method() !== 'PATCH' || committedOffset) {
      await route.continue()
      return
    }
    try {
      uploadURL = route.request().url()
      await fileField.getByRole('progressbar', { name: 'Uploading file' }).waitFor()
      await fileField.getByText(basename(fixture), { exact: true }).waitFor()
      if (captures) await fileField.screenshot({ path: join(captures, `${client}-${target}-progress.png`) })
      const saved = await route.fetch()
      assert.equal(saved.status(), 204)
      committedOffset = saved.headers()['upload-offset']
      assert.ok(Number(committedOffset) > 0)
      if (legacyResume) {
        await input.evaluate((element, url) => {
          const key = Object.keys(localStorage).find(key => key.startsWith('tus::["flint-tus-sha256-blocks-v1"') &&
            JSON.parse(localStorage.getItem(key)).uploadUrl === url)
          if (!key) throw new Error('Missing saved TUS URL')
          const [, target, endpoint, name, size] = JSON.parse(key.slice('tus::'.length, key.lastIndexOf('::')))
          const legacy = JSON.stringify(['flint-tus', target, endpoint, name, size, element.files[0].lastModified])
          localStorage.setItem(`tus::${legacy}::legacy`, localStorage.getItem(key))
          localStorage.removeItem(key)
        }, uploadURL)
      }
      if (restartToken) {
        const restart = await page.request.post(origin + '/__flint-video-fixture/restart', {
          headers: { 'X-Fixture-Restart': restartToken }, timeout: 25000,
        })
        assert.equal(restart.status(), 204, await restart.text())
        const head = await page.request.head(uploadURL, { headers: { 'Tus-Resumable': '1.0.0' } })
        assert.equal(head.status(), 200)
        assert.equal(head.headers()['upload-offset'], committedOffset, 'Restart lost the committed offset.')
      }
      const result = await page.request.post(origin + '/admin/logout', {
        form: { _token: token }, maxRedirects: 0,
      })
      assert.ok(result.status() >= 300 && result.status() < 400)
      await route.abort('connectionreset')
    } catch (error) {
      routeFailure = error
      await route.abort().catch(() => {})
    } finally {
      resolveCut()
    }
  }
  const createLegacy = async route => {
    if (route.request().method() !== 'POST') return route.continue()
    const headers = await route.request().allHeaders()
    delete headers['x-flint-upload-fingerprint']
    await route.continue({ headers })
  }
  if (legacyResume) await page.route(origin + uploadPath, createLegacy)
  await page.route(`**${uploadPath}/**`, interrupt)
  await page.keyboard.press('Tab')
  await page.keyboard.press('Shift+Tab')
  assert.ok(await input.evaluate(element => element === document.activeElement && element.matches(':focus-visible')))
  assert.equal(await fileField.locator('.flint-file-choice').evaluate(el => getComputedStyle(el).outlineStyle), 'solid')
  const [chooser] = await Promise.all([page.waitForEvent('filechooser', { timeout: 5000 }), input.press('Space')])
  await chooser.setFiles(fixture)
  await Promise.race([cut, page.waitForTimeout(restartToken ? 30000 : 12000).then(() => { throw Error('The first PATCH was not committed.') })])
  if (routeFailure) throw routeFailure
  const denied = await page.request.head(uploadURL, {
    headers: { 'Tus-Resumable': '1.0.0' }, maxRedirects: 0,
  })
  assert.ok([302, 303, 401, 403].includes(denied.status()), 'Logged-out session could read the offset.')
  await page.unroute(`**${uploadPath}/**`, interrupt)
  if (legacyResume) await page.unroute(origin + uploadPath, createLegacy)

  const other = await browser.newPage(browserContext)
  await login(other, 'other-video-owner@example.test')
  await other.goto(origin + edit)
  await other.getByLabel(videoLabel, { exact: true }).waitFor()
  const stolen = await other.request.head(uploadURL, {
    headers: { 'Tus-Resumable': '1.0.0', 'X-Flint-Upload-Prefix': '1' }, maxRedirects: 0,
  })
  assert.equal(stolen.status(), 403, 'Another owner could resume this upload.')
  assert.equal(stolen.headers()['x-flint-upload-prefix'], undefined)
  const otherToken = await other.locator('meta[name="csrf-token"]').getAttribute('content')
  assert.ok(otherToken)
  const hostilePatch = await other.request.patch(uploadURL, {
    headers: {
      'Tus-Resumable': '1.0.0',
      'Upload-Offset': committedOffset,
      'Content-Type': 'application/offset+octet-stream',
      'X-CSRF-TOKEN': otherToken,
    },
    data: Buffer.from([0]),
    maxRedirects: 0,
  })
  assert.equal(hostilePatch.status(), 403, 'Another owner could write into this upload.')
  await other.close()

  await login(page)
  await page.goto(origin + edit)
  if (!seller && !message && !photoEnabled) assert.equal(await page.getByLabel('Product photo', { exact: true }).count(), 0)
  const csrf = await page.locator('meta[name="csrf-token"]').getAttribute('content')
  const otherCollection = message ? '/admin/demo-products' : '/admin/demo-messages'
  const otherVideoLabel = message ? 'Product video' : 'Message video'
  if (crossTarget) {
    const matching = await browser.newPage(browserContext)
    await login(matching)
    await matching.goto(origin + edit.replace(collection, otherCollection))
    await matching.getByLabel(otherVideoLabel, { exact: true }).waitFor()
    await matching.close()
  }
  if (legacyResume) {
    const blockNewUpload = async route => {
      if (route.request().method() !== 'POST') return route.continue()
      await route.fulfill({ status: 413 })
    }
    await page.route(origin + uploadPath, blockNewUpload)
    const freshAttempt = page.waitForResponse(r => r.url() === origin + uploadPath && r.status() === 413)
    await input.evaluate((element, bytes) => {
      const key = Object.keys(localStorage).find(key => key.endsWith('::legacy'))
      const [, , , name, , lastModified] = JSON.parse(key.slice('tus::'.length, key.lastIndexOf('::')))
      const different = Uint8Array.from(bytes)
      different[0] ^= 1
      const transfer = new DataTransfer()
      transfer.items.add(new File([different], name, { type: 'video/mp4', lastModified }))
      element.files = transfer.files
      element.dispatchEvent(new Event('change', { bubbles: true }))
    }, [...readFileSync(fixture)])
    await freshAttempt
    await fileField.getByRole('status').getByText('Upload failed').waitFor()
    const head = await page.request.head(uploadURL, { headers: { 'Tus-Resumable': '1.0.0' } })
    assert.equal(head.headers()['upload-offset'], committedOffset, 'A different file changed the legacy upload.')
    await page.unroute(origin + uploadPath, blockNewUpload)
    await fileField.getByRole('button', { name: 'Clear selection' }).click()
  }
  const expectedCreates = legacyResume ? 2 : 1
  const completed = crossTarget
    ? page.waitForResponse(r => r.url() === uploadURL + '/complete' && r.status() === 202)
    : undefined
  const resume = page.waitForResponse(r => r.url() === uploadURL && r.request().method() === 'HEAD' && r.status() === 200)
  await page.getByLabel(videoLabel, { exact: true }).setInputFiles(fixture)
  const resumedHeaders = (await resume).headers()
  assert.equal(resumedHeaders['upload-offset'], committedOffset)
  if (legacyResume) assert.match(resumedHeaders['x-flint-upload-prefix'], /^[0-9a-f]{64}$/)
  assert.equal(creates, expectedCreates, 'The browser started a duplicate upload.')
  if (completed) {
    const receipt = String((await (await completed).json()).file.id)
    const statusURL = edit.replace(collection, otherCollection).replace(/\/edit$/, '') + '/files/video/tus-status'
    const rejected = await page.request.post(origin + statusURL, {
      headers: { 'X-CSRF-TOKEN': csrf, Accept: 'application/json' }, data: { receipt },
    })
    assert.equal(rejected.status(), 404, 'The receipt crossed into a different Resource with the same record ID.')
  }
  const ready = fileField.getByRole('status')
  await ready.getByText('Uploaded, not yet attached', { exact: true }).waitFor()
  await ready.getByText('Save this record to attach the file.', { exact: true }).waitFor()
  assert.equal((await page.request.get(origin + edit.replace(/\/edit$/, '') + '/files/' + fieldKey)).status(), 404,
    'A finalized TUS object must not be attached before Save.')
  if (photoEnabled) await page.getByLabel('Product photo', { exact: true }).setInputFiles(photo)
  await page.getByRole('button', { name: saveLabel, exact: true }).click()
  await page.waitForURL(origin + collection)
  const link = edit.replace(/\/edit$/, '') + '/files/' + fieldKey
  const photoLink = edit.replace(/\/edit$/, '') + '/files/photo'
  await row.getByRole('button', { name: 'View', exact: true }).click()
  const detail = page.getByRole('dialog', { name: message ? 'View record' : recordLabel, exact: true })
  const detailPlayer = detail.locator('video[controls]')
  await detailPlayer.waitFor()
  assert.equal(new URL(await detailPlayer.getAttribute('src'), origin).href, origin + link)
  await detailPlayer.evaluate(element => {
    element.muted = true
    return element.play()
  })
  await page.waitForFunction(() => document.querySelector('.flint-record-detail video')?.currentTime > 0)
  if (photoEnabled) {
    const detailPhoto = detail.getByRole('img', { name: 'Product photo' })
    await detailPhoto.waitFor()
    assert.equal(new URL(await detailPhoto.getAttribute('src'), origin).href, origin + photoLink)
  }
  await detail.getByRole('button', { name: 'Close', exact: true }).click()
  await page.goto(origin + edit)
  const player = page.locator('video[controls]')
  await player.waitFor()
  await fileField.getByText('Saved file', { exact: true }).waitFor()
  await fileField.getByText('Replace file', { exact: true }).waitFor()
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  assert.equal(new URL(await player.getAttribute('src'), origin).href, origin + link)
  await player.evaluate(element => {
    element.muted = true
    return element.play()
  })
  await page.waitForFunction(() => document.querySelector('video')?.currentTime > 0)
  if (captures) await player.evaluate(element => element.pause())
  if (captures) {
    await fileField.screenshot({ path: join(captures, `${client}-${target}-mobile-light.png`) })
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await fileField.screenshot({ path: join(captures, `${client}-${target}-desktop-dark.png`) })
    await page.setViewportSize({ width: 390, height: 844 })
    await page.emulateMedia({ colorScheme: 'light' })
  }
  if (photoEnabled) {
    const preview = page.getByRole('img', { name: 'Product photo', exact: true })
    await preview.waitFor()
    await preview.evaluate(img => img.decode())
    const photoResponse = await page.request.get(origin + photoLink)
    assert.equal(photoResponse.status(), 200)
    assert.equal(photoResponse.headers()['cache-control'], 'private, no-store')
    assert.deepEqual(await photoResponse.body(), photo.buffer)
  }
  const response = await page.request.get(origin + link)
  assert.equal(response.status(), 200)
  const bytes = readFileSync(fixture)
  assert.deepEqual(await response.body(), bytes)
  assert.equal(response.headers()['cache-control'], 'private, no-store')
  const range = await page.request.get(origin + link, { headers: { Range: 'bytes=0-15' } })
  assert.equal(range.status(), 206)
  assert.deepEqual(await range.body(), bytes.subarray(0, 16))
  const guest = await browser.newPage(browserContext)
  assert.equal((await guest.request.get(origin + link, { maxRedirects: 0 })).status(), 302)
  if (photoEnabled) assert.equal((await guest.request.get(origin + photoLink, { maxRedirects: 0 })).status(), 302)
  assert.equal(creates, expectedCreates, 'The completed form used a duplicate upload.')
  if (!seller) {
    await page.goto(origin + collection)
    await row.getByRole('button', { name: 'Move to trash', exact: true }).click()
    await page.getByRole('dialog')
      .getByRole('button', { name: 'Move to trash', exact: true }).click()
    await row.waitFor({ state: 'hidden' })
    assert.equal((await page.request.get(origin + link)).status(), 404, 'Trashed record exposed its stored video.')
    await page.goto(origin + collection + '?filter.deleted=true')
    await row.getByRole('button', { name: 'Restore', exact: true }).click()
    await row.waitFor({ state: 'hidden' })
    await page.goto(origin + edit)
    await page.locator('video[controls]').waitFor()
    const restored = await page.request.get(origin + link)
    assert.equal(restored.status(), 200)
    assert.deepEqual(await restored.body(), bytes)
  }
  // Existing objects are detached on save, never by reusing the in-flight
  // TUS discard action. The photo and video can be cleared atomically.
  const field = label => page.locator('.flint-field').filter({ has: page.getByLabel(label, { exact: true }) })
  const videoField = field(videoLabel)
  const photoField = field('Product photo')
  await input.setInputFiles({ name: 'invalid-replacement.mp4', mimeType: 'video/mp4', buffer: Buffer.alloc(0) })
  await fileField.getByRole('status').getByText('Upload failed').waitFor()
  await fileField.getByText('invalid-replacement.mp4', { exact: true }).waitFor()
  await fileField.getByText('Saved file', { exact: true }).waitFor()
  await player.waitFor()
  await fileField.getByRole('button', { name: 'Clear selection' }).click()
  await videoField.getByRole('button', { name: 'Remove file', exact: true }).click()
  await videoField.getByText('File will be removed when you save.').waitFor()
  assert.equal((await page.request.get(origin + link)).status(), 200)
  await videoField.getByRole('button', { name: 'Undo removal', exact: true }).click()
  await player.waitFor()
  await videoField.getByRole('button', { name: 'Remove file', exact: true }).click()
  if (photoEnabled) await photoField.getByRole('button', { name: 'Remove file', exact: true }).click()
  await page.getByRole('button', { name: saveLabel, exact: true }).click()
  await page.waitForURL(origin + collection)
  await page.goto(origin + edit)
  await videoField.getByLabel(videoLabel, { exact: true }).waitFor()
  assert.equal(await player.count(), 0)
  assert.equal((await page.request.get(origin + link)).status(), 404)
  if (photoEnabled) {
    assert.equal(await page.getByRole('img', { name: 'Product photo', exact: true }).count(), 0)
    assert.equal((await page.request.get(origin + photoLink)).status(), 404)
  }
  // A prepared upload survives reopening. Only a versioned save attaches it.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.locator('.flint-locale summary').click()
  await page.getByRole('button', { name: 'Русский', exact: true }).click()
  await page.getByRole('button', { name: saveLabelRU, exact: true }).waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  const localizedLabel = seller ? 'Видео продавца' : message ? videoLabel : 'Видео'
  const localizedInput = page.getByLabel(localizedLabel, { exact: true })
  const localizedField = page.locator('.flint-file-field').filter({ has: localizedInput })
  const localizedStatus = localizedField.getByRole('status')
  const pendingFile = name => ({ name, mimeType: 'video/mp4', buffer: bytes })
  const waitForPending = async name => {
    await localizedInput.setInputFiles(pendingFile(name))
    await localizedStatus.getByText('Файл загружен, но ещё не прикреплён', { exact: true }).waitFor()
    await localizedStatus.getByText('Сохраните запись, чтобы прикрепить файл.', { exact: true }).waitFor()
  }
  const uploadsBeforeReselect = creates
  await waitForPending(basename(fixture))
  assert.equal(creates, uploadsBeforeReselect + 1, 'Selecting the same file reused a consumed receipt.')
  await localizedField.getByRole('button', { name: 'Не прикреплять', exact: true }).click()
  assert.ok(await localizedInput.evaluate(element => element === document.activeElement && element.files.length === 0))
  await localizedStatus.waitFor({ state: 'hidden' })
  assert.equal((await page.request.get(origin + link)).status(), 404, 'Discard attached a pending file.')
  await waitForPending('pending-leave.mp4')
  await page.getByRole('link', { name: 'Отмена', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Отбросить изменения', exact: true }).click()
  await page.waitForURL(origin + collection)
  await page.goto(origin + edit)
  await localizedField.getByText('Файл не выбран', { exact: true }).waitFor()
  assert.equal(await player.count(), 0)
  assert.equal((await page.request.get(origin + link)).status(), 404, 'Leaving and reopening attached a pending file.')
  const recovered = localizedField.locator('.flint-file-section').filter({ hasText: 'pending-leave.mp4' })
  assert.ok(Date.parse(await recovered.locator('time').getAttribute('datetime')) > Date.now())
  assert.equal(await page.getByRole('button', { name: saveLabelRU, exact: true }).isDisabled(), true)
  await recovered.getByRole('button', { name: 'Выбрать этот файл', exact: true }).click()
  await localizedStatus.getByText('Сохраните запись, чтобы прикрепить файл.', { exact: true }).waitFor()
  assert.equal((await page.request.get(origin + link)).status(), 404)
  await page.getByRole('button', { name: saveLabelRU, exact: true }).click()
  await page.waitForURL(origin + collection)
  const recoveredBytes = await page.request.get(origin + link)
  assert.equal(recoveredBytes.status(), 200)
  assert.deepEqual(await recoveredBytes.body(), bytes)
  console.log(`PASS ${target} MP4: exact resumed offset after sign-in, cross-owner rejection, single upload, private bytes, playback, removal, and localized discard/reopen${restartToken ? ' after process replacement' : ''}.`)
} finally {
  await browser.close()
}
