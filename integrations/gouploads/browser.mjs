import assert from 'node:assert/strict'
import { pathToFileURL } from 'node:url'

const [modulePath, origin, variant, mode] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(modulePath))
const browser = await chromium.launch({ args: ['--no-sandbox'] })
try {
  const parts = mode === 's3' || mode === 'native-s3'
  const header = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg==', 'base64')
  const chunkSize = parts ? 5 * 1024 * 1024 : 32
  const png = parts ? Buffer.concat([header, Buffer.alloc(chunkSize * 2 + 73 - header.length, 171)]) : header
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, extraHTTPHeaders: { 'X-Upload-Fixture': 'local' } })
  const page = await ctx.newPage()
  let interrupted = false
  let resumed = false
  let creates = 0
  let pending = false
  await page.route('**/uploads/tus**', async route => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path === '/uploads/tus' && request.method() === 'POST') creates++
    if (request.method() === 'PATCH' && !interrupted) {
      const response = await route.fetch()
      assert.equal(response.status(), 204, response.status() === 204 ? undefined : await response.text())
      assert.equal(response.headers()['upload-offset'], String(chunkSize))
      interrupted = true
      // Lose the first response after the actual server accepted the bytes.
      await route.abort('connectionreset')
      return
    }
    if (interrupted && request.method() === 'HEAD') {
      const response = await route.fetch()
      assert.equal(response.headers()['upload-offset'], String(chunkSize))
      resumed = true
      await route.fulfill({ response })
      return
    }
    await route.continue()
  })
  page.on('response', response => {
    if (response.url().endsWith('/tus-status') && response.status() === 202) pending = true
  })
  page.on('pageerror', error => console.error('page error:', error.message))
  await page.goto(origin + '/admin/products/1/edit')
  const save = page.getByRole('button', { name: 'Save', exact: true })
  assert.ok(await save.isDisabled())
  await page.locator('#field-photo').setInputFiles({ name: 'fixture.png', mimeType: 'image/png', buffer: png })
  try {
    await page.getByText('Uploaded, not yet attached', { exact: true }).waitFor({timeout: parts ? 60_000 : 12_000})
  } catch (error) {
    console.error((await page.locator('body').innerText()).slice(-1600))
    console.error(await page.locator('.flint-field').last().evaluate(node => node.outerHTML))
    throw error
  }
  assert.ok(interrupted && resumed && pending)
  assert.equal(creates, 1)
  assert.ok(await save.isEnabled())
  await save.click()
  await page.waitForURL('**/admin/products')
  await page.goto(origin + '/admin/products/1/edit')
  await page.waitForFunction(() => document.querySelector('img.flint-file-preview')?.naturalWidth === 1)
  if (parts || mode === 'native-local') {
    const src = await page.locator('img.flint-file-preview').getAttribute('src')
    const offset = parts ? chunkSize * 2 : chunkSize
    const response = await ctx.request.get(origin + src, { headers: { Range: `bytes=${offset}-` } })
    assert.equal(response.status(), 206)
    assert.deepEqual(await response.body(), png.subarray(offset))
    const object = await ctx.request.get(origin + src)
    assert.deepEqual(await object.body(), png)
    const untrusted = await browser.newContext()
    try {
      assert.equal((await untrusted.request.get(origin + src)).status(), 403)
    } finally {
      await untrusted.close()
    }
  }
  console.log('PASS ' + variant + ': interrupted PATCH, HEAD resume, queued finalization, save, rendered image')
} finally {
  await browser.close()
}
