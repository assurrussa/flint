import assert from 'node:assert/strict'

// Exercise the real image processor from the same article editor as video.
// Wide, two-tone input distinguishes both the file and its two presets.
export async function verifyManagedPhoto(page, browser, editor, articleURL) {
  const base = new URL(articleURL).origin
  const png = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 1600
    canvas.height = 800
    const ctx = canvas.getContext('2d')
    ctx.fillStyle = '#336699'
    ctx.fillRect(0, 0, 800, 800)
    ctx.fillStyle = '#cc8844'
    ctx.fillRect(800, 0, 800, 800)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await editor.press('End')
  await editor.press('Enter')
  await page.getByRole('button', { name: 'Insert image', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Insert image' })
  await dialog.locator('input[type=file]').setInputFiles({
    name: 'horizon.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64'),
  })
  await page.getByRole('dialog', { name: 'Prepare image' }).getByRole('button', { name: 'Insert original' }).click()
  const image = editor.getByRole('img', { name: 'horizon.png' })
  const link = new URL(await image.getAttribute('src'), base)
  assert.equal(link.origin, base)
  const id = link.pathname.match(/\/richtext-images\/body\/attachment-(\d+)$/)?.[1]
  assert.ok(id, 'missing stable photo placement')
  assert.ok(link.href.startsWith(articleURL.replace(/\/edit$/, '/richtext-images/')))
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await page.waitForURL(base + '/admin/demo-messages')
  const file = base + '/admin/demo-message-attachments/' + id + '/files/file'
  const variants = [[file + '?variant=preview', 320], [file + '?variant=primary', 1280], [file, 1280]]
  for (const [url, width] of variants) {
    const matches = () => page.evaluate(async ({ url, width }) => {
      const response = await fetch(url, { cache: 'no-store' })
      if (!response.ok) return false
      const data = await response.blob()
      if (data.type !== 'image/png') return false
      const bitmap = await createImageBitmap(data)
      try {
        if (bitmap.width !== width || bitmap.height !== width / 2) return false
        const canvas = document.createElement('canvas')
        canvas.width = width
        canvas.height = width / 2
        const ctx = canvas.getContext('2d')
        ctx.drawImage(bitmap, 0, 0)
        const color = x => Array.from(ctx.getImageData(x, 8, 1, 1).data).join(',')
        return color(8) === '51,102,153,255' && color(width - 9) === '204,136,68,255'
      } finally {
        bitmap.close()
      }
    }, { url, width })
    const deadline = Date.now() + 30000
    while (!await matches()) {
      assert.ok(Date.now() < deadline, 'The photo did not reach ' + width + ' pixels with the expected colors')
      await new Promise(resolve => setTimeout(resolve, 300))
    }
  }

  const loaded = await page.request.get(link.href)
  assert.equal(loaded.status(), 200)
  assert.match(loaded.headers()['cache-control'], /no-store/)
  assert.equal((await loaded.body()).readUInt32BE(16), 1280)
  await page.goto(articleURL)
  assert.equal(new URL(await image.getAttribute('src'), base).href, link.href)
  assert.deepEqual(await image.evaluate(async img => {
    await img.decode()
    return [img.naturalWidth, img.naturalHeight]
  }), [1280, 640])
  const visitor = await browser.newContext()
  try {
    const urls = [link.href, ...variants.map(([url]) => url)]
    for (const url of urls) {
      const response = await visitor.request.get(url, { maxRedirects: 0 })
      assert.ok([302, 303, 401, 403, 404].includes(response.status()), 'guest read a private photo')
    }
    const member = await visitor.newPage()
    await member.goto(base + '/admin/login?lang=en')
    await member.getByLabel('Email', { exact: true }).fill('media-member@example.test')
    await member.getByLabel('Password', { exact: true }).fill(process.env.FLINT_VIDEO_TEST_PASSWORD)
    await member.getByRole('button', { name: 'Sign in' }).click()
    await member.waitForURL(base + '/admin')
    for (const url of [articleURL.replace(/\/edit$/, '/view'), ...urls]) {
      const response = await visitor.request.get(url, { maxRedirects: 0 })
      assert.equal(response.status(), 403, 'expected a signed-in member without access to this post')
    }
  } finally {
    await visitor.close()
  }
}
