import assert from 'node:assert/strict'
import { pathToFileURL } from 'node:url'

const [module, origin, edit] = process.argv.slice(2)
const { chromium } = await import(pathToFileURL(module).href)
const browser = await chromium.launch({ args: ['--no-sandbox'] })
try {
  const page = await browser.newPage()
  page.setDefaultTimeout(10000)
  await page.goto(origin + '/admin/login?lang=en')
  await page.getByLabel('Email', { exact: true }).fill('video-owner@example.test')
  await page.getByLabel('Password', { exact: true }).fill(process.env.FLINT_VIDEO_TEST_PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await page.waitForURL(origin + '/admin')
  await page.goto(origin + edit)

  const file = page.getByRole('group', { name: 'File', exact: true })
  const retry = file.getByRole('button', { name: 'Retry processing', exact: true })
  const status = file.getByRole('status')
  await status.filter({ hasText: 'Processing failed; original kept' }).waitFor()
  await retry.waitFor()
  assert.equal(await page.locator('input[type=file]').count(), 0, 'the saved attachment has no file replacement control')
  assert.equal(await file.getByRole('button', { name: 'Remove file', exact: true }).count(), 0)
  const retried = page.waitForResponse(reply => reply.request().method() === 'POST' && reply.url().endsWith('/processing-retry'))
  await retry.click()
  assert.equal((await retried).status(), 202)
  await status.filter({ hasText: 'Processed file ready' }).waitFor()
} finally {
  await browser.close()
}
