import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { verifyManagedPhoto } from './managed-photo.mjs'

const [module, origin] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(module).href)
const browser = await chromium.launch({ args: ['--no-sandbox'] })
const mode = process.env.FLINT_TEST_PROCESSING_SOCKET
const real = mode === 'real'
const managed = real && process.env.FLINT_TEST_MANAGED_MEDIA === 'true'
const automatic = real && process.env.FLINT_TEST_PROCESSING_ALL === 'true'
const fail = mode === 'failed'
const socketMode = ['dropped', 'delivered'].includes(mode) ? mode : ''
const deadline = (promise, message) => {
  let timer
  return Promise.race([promise, new Promise((_, fail) => {
    timer = setTimeout(() => fail(new Error(message)), 12000)
  })]).finally(() => clearTimeout(timer))
}
try {
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } })
  if (socketMode === 'dropped') {
    await page.addInitScript(() => {
      const Native = window.WebSocket
      window.WebSocket = class extends Native {
        constructor(...args) {
          super(...args)
          this.addEventListener('message', event => {
            try {
              if (JSON.parse(event.data).event === 'UploadUpdated') {
                window.__flintDiscardedHint = true
                event.stopImmediatePropagation()
              }
            } catch {}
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
  await page.goto(origin + '/admin/demo-sellers')
  const seller = page.getByRole('row').filter({ hasText: 'Northwind Works' })
  await seller.getByRole('link', { name: 'Edit', exact: true }).click()
  await page.waitForURL('**/demo-sellers/*/edit')
  await page.locator('.flint-file-field').getByLabel('Seller clip', { exact: true }).waitFor()
  const automaticNotice = 'New MP4 uploads automatically get a compressed copy.'
  if (automatic) await page.getByText(automaticNotice, { exact: true }).waitFor()
  else await page.getByRole('checkbox', { name: 'Create a compressed copy' }).waitFor()
  await page.goto(origin + '/admin/demo-products')
  const product = page.getByRole('row').filter({ has: page.getByText('Desk Mat', { exact: true }) })
  await product.getByRole('link', { name: 'Edit', exact: true }).click()
  await page.waitForURL('**/demo-products/*/edit')
  const file = page.getByLabel('Product video', { exact: true })
  const field = page.locator('.flint-file-field').filter({ has: file })
  const choose = field.getByRole('checkbox', { name: 'Create a compressed copy' })
  if (automatic) {
    await field.getByText(automaticNotice, { exact: true }).waitFor()
    assert.equal(await choose.count(), 0)
  } else {
    await choose.waitFor()
    assert.equal(await choose.isChecked(), false)
  }
  const clip = {
    name: 'sample.mp4', mimeType: 'video/mp4',
    buffer: Buffer.from(readFileSync(new URL('./clip.mp4.b64', import.meta.url), 'utf8').trim(), 'base64'),
  }
  const chooseUpload = async () => {
    const sent = page.waitForRequest(request => request.method() === 'POST' && request.url() === origin + '/admin/media/tus')
    await file.setInputFiles(clip)
    const request = await sent
    await field.getByText('Save this record to attach the file.').waitFor()
    return Object.fromEntries(request.headers()['upload-metadata'].split(',').map(entry => {
      const [key, value = ''] = entry.trim().split(' ')
      return [key, Buffer.from(value, 'base64').toString('utf8')]
    }))
  }
  if (!automatic) {
    const original = await chooseUpload()
    assert.equal(original.context, 'starter-video')
    assert.equal(original.flint_media_process, undefined)
    assert.equal(await choose.isDisabled(), true)
    await field.getByRole('button', { name: 'Do not attach' }).click()
    await choose.check()
  }
  const processing = await chooseUpload()
  if (managed) {
    assert.equal(processing.context, 'starter-video')
    assert.equal(processing.flint_media_process, 'true')
  } else assert.match(processing.context, /^starter-video-process-/)
  // The original can be attached even while the derivative is being made.
  const edit = page.url()
  await page.getByRole('button', { name: 'Save all changes', exact: true }).click()
  await page.waitForURL(origin + '/admin/demo-products')
  const subscribed = Promise.withResolvers()
  const hinted = Promise.withResolvers()
  if (socketMode) page.on('websocket', socket => {
    socket.on('framereceived', ({ payload }) => {
      let event
      try { event = JSON.parse(payload.toString()) } catch { return }
      if (!event.channel?.startsWith('private-flint-upload.')) return
      if (event.event === 'pusher_internal:subscription_succeeded') subscribed.resolve()
      if (event.event === 'UploadUpdated') hinted.resolve(event)
    })
  })
  await page.goto(edit)
  await field.locator('video').waitFor()
  const original = await field.locator('video').getAttribute('src')
  assert.ok(original)
  if (!real || managed) {
    await field.getByText('Preparing compressed copy', { exact: true }).waitFor()
    const before = await page.request.get(origin + original + '?variant=processed')
    assert.equal(before.status(), 404)
    if (managed) {
      const source = await page.request.get(origin + original)
      assert.equal(source.status(), 200)
      assert.deepEqual(await source.body(), clip.buffer)
      await field.locator('video').evaluate(async video => {
        video.muted = true
        await video.play()
        video.pause()
      })
    }
    if (socketMode) await deadline(subscribed.promise, 'Private processing status subscription did not complete')
    const release = await page.request.post(origin + '/__flint-video-fixture/release', {
      headers: { 'X-Fixture-Release': process.env.FLINT_TEST_UPLOAD_RELEASE_TOKEN },
    })
    assert.equal(release.status(), 204)
    if (socketMode) {
      const event = await deadline(hinted.promise, 'No private completion hint was sent')
      assert.deepEqual(JSON.parse(event.data), {})
      assert.equal(await page.evaluate(() => !!window.__flintDiscardedHint), socketMode === 'dropped')
    }
  }
  if (fail) {
    const failed = field.getByText('Compression failed; original kept', { exact: true })
    await failed.waitFor()
    assert.equal(await field.getByRole('link', { name: 'Download compressed copy' }).count(), 0)
    const originalResponse = await page.request.get(origin + original)
    assert.equal(originalResponse.status(), 200)
    assert.deepEqual(await originalResponse.body(), clip.buffer)
    await page.reload()
    await failed.waitFor()
  } else {
    await field.getByText('Compressed copy ready', { exact: true }).waitFor()
    const download = field.getByRole('link', { name: 'Download compressed copy' })
    const copy = await download.getAttribute('href')
    assert.equal(copy, original + '?variant=processed')
    const response = await page.request.get(origin + copy)
    assert.equal(response.status(), 200)
    assert.match(response.headers()['content-disposition'], /^attachment/)
    const copyBytes = await response.body()
    if (real) {
      assert.equal(copyBytes.subarray(4, 8).toString('ascii'), 'ftyp')
      assert.notDeepEqual(copyBytes, clip.buffer)
    } else {
      assert.deepEqual(copyBytes, Buffer.concat([clip.buffer, Buffer.from([0, 0, 0, 8, 102, 114, 101, 101])]))
    }
    const currentResponse = await page.request.get(origin + original)
    assert.equal(currentResponse.status(), 200)
    assert.deepEqual(await currentResponse.body(), managed ? copyBytes : clip.buffer)
    if (managed) {
      const range = await page.request.get(origin + original, { headers: { Range: 'bytes=4-7' } })
      assert.equal(range.status(), 206)
      assert.equal((await range.body()).toString('ascii'), 'ftyp')
    }
    await page.reload()
    await download.waitFor()
    const guest = await browser.newContext()
    try {
      const blocked = await guest.request.get(origin + copy, { maxRedirects: 0 })
      assert.ok([302, 303, 401, 403, 404].includes(blocked.status()))
    } finally { await guest.close() }
  }
  if (real && !fail) {
    await page.goto(origin + '/admin/demo-messages')
    const article = page.getByRole('row').filter({ hasText: 'A morning by the coast' })
    await article.getByRole('link', { name: 'Edit', exact: true }).click()
    await page.waitForURL('**/demo-messages/*/edit')
    const articleURL = page.url()
    const editor = page.locator('[contenteditable=true]').first()
    await editor.press('End')
    await editor.press('Enter')
    await page.getByRole('button', { name: 'Insert video', exact: true }).click()
    const picker = page.getByRole('dialog', { name: 'Insert video' })
    const compress = picker.getByRole('checkbox', { name: 'Create a compressed copy' })
    if (automatic) {
      await picker.getByText(automaticNotice, { exact: true }).waitFor()
      assert.equal(await compress.isVisible(), false)
    } else await compress.check()
    assert.equal(await picker.locator('input[type=file]').isVisible(), false)
    await picker.locator('input[type=file]').setInputFiles(clip)
    const compressedChoice = picker.getByRole('button', { name: 'Insert compressed copy', exact: true })
    if (managed) {
      await compressedChoice.waitFor()
      await picker.getByRole('button', { name: clip.name, exact: true }).click()
    } else await compressedChoice.click()
    const player = editor.locator('video').last()
    const selected = new URL(await player.getAttribute('src'), origin)
    assert.equal(selected.searchParams.get('variant'), managed ? 'primary' : 'compressed')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await page.waitForURL(origin + '/admin/demo-messages')
    await page.goto(articleURL)
    assert.equal(new URL(await player.getAttribute('src'), origin).href, selected.href)
    await player.evaluate(async video => {
      video.muted = true
      await video.play()
      video.pause()
    })
    const guest = await browser.newContext()
    try {
      const denied = await guest.request.get(selected.href, { headers: { Range: 'bytes=4-7' }, maxRedirects: 0 })
      assert.ok([302, 303, 401, 403, 404].includes(denied.status()))
    } finally { await guest.close() }
    const range = await page.request.get(selected.href, { headers: { Range: 'bytes=4-7' } })
    assert.equal(range.status(), 206)
    assert.equal((await range.body()).toString('ascii'), 'ftyp')
    selected.searchParams.delete('variant')
    const currentResponse = await page.request.get(selected.href)
    assert.equal(currentResponse.status(), 200)
    const current = await currentResponse.body()
    if (managed) assert.notDeepEqual(current, clip.buffer)
    else assert.deepEqual(current, clip.buffer)
    if (managed) await verifyManagedPhoto(page, browser, editor, articleURL)
  }
} finally {
  await browser.close()
}
