import assert from 'node:assert/strict'
import { mkdir, readdir, readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { join } from 'node:path'

const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [, , origin] = process.argv
const report = process.env.FLINT_REPORT_DIR
if (report) await mkdir(join(report, 'gallery'), { recursive: true })
const directory = new URL('../../ui/src/shared/examples/', import.meta.url)
const names = (await readdir(directory)).filter(file => file.endsWith('.tsx')).map(file => file.slice(0, -4)).sort()

const browser = await chromium.launch()
try {
  for (const client of ['react', 'vue']) {
    for (const width of [1280, 320]) {
      const page = await browser.newPage({
        viewport: { width, height: 814 }, colorScheme: width === 320 ? 'dark' : 'light',
      })
      page.setDefaultTimeout(5000)
      await page.addInitScript(enabled => {
        Object.defineProperty(navigator, 'clipboard', {
          value: enabled ? { async writeText(value) { window.copied = value } } : undefined,
        })
      }, width === 1280)
      const failures = []
      page.on('pageerror', error => failures.push(error.message))
      page.on('console', message => { if (message.type() === 'error') failures.push(message.text()) })
      page.on('request', request => {
        if (request.method() !== 'GET' || new URL(request.url()).origin !== origin ||
          ['fetch', 'xhr'].includes(request.resourceType())) failures.push(request.method() + ' ' + request.url())
      })
      await page.goto(origin + '/' + client + '/gallery/')
      const select = page.getByLabel('Select a component')
      const source = page.locator('.flint-example-source')
      const code = source.locator('pre code')
      const copy = source.getByRole('button', { name: 'Copy code' })
      await expect(select).toHaveValue('Button')
      await expect(source.getByRole('tab', { selected: true })).toHaveText(client === 'vue' ? 'Vue' : 'React')
      assert.deepEqual(await select.locator('option').allTextContents(), names)
      await page.evaluate(() => document.fonts.ready)
      if (report) await page.screenshot({ path: join(report, 'gallery', client + '-' + width + '.png') })
      for (const name of names) {
        try {
          await select.selectOption({ label: name })
          const demo = page.locator('[data-example="' + name + '"]')
          await expect(demo).toBeVisible()
          if (width === 1280) {
            for (const [key, extension] of [['Home', '.tsx'], ['End', '.vue']]) {
              await source.getByRole('tab', { selected: true }).press(key)
              const expected = await readFile(new URL(name + extension, directory), 'utf8')
              await expect.poll(() => code.textContent()).toBe(expected)
              await copy.click()
              await expect(source.getByRole('status')).toHaveText('Code copied')
              assert.equal(await page.evaluate(() => window.copied), expected)
            }
            await exercise(page, name)
          } else if (name === 'Button') {
            await copy.click()
            await expect(source.getByRole('status')).toHaveText('Code selected. Copy it from the page.')
            assert.equal(await page.evaluate(() => getSelection().getRangeAt(0).cloneContents().textContent), await code.textContent())
          }
          assert(await demo.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
          assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
          assert.deepEqual(failures, [])
        } catch (error) {
          console.error(client, width, name, (await demoSnapshot(page)).slice(0, 500))
          throw error
        }
      }
      await page.close()
      console.log('PASS', client, width, names.length, 'live examples, clipboard and local interactions')
    }
  }
} finally {
  await browser.close()
}

function demoSnapshot(page) {
  return page.locator('[data-example]').ariaSnapshot({ timeout: 1000 }).catch(() => '')
}

// Exercise each example in isolation. No gallery example needs a server.
async function exercise(page, name) {
  const demo = page.locator('[data-example="' + name + '"]')
  const button = label => demo.getByRole('button', { name: label, exact: true })
  const text = demo.getByRole('textbox')
  const output = demo.locator('output')
  switch (name) {
    case 'Alert':
      await button('Mark as ready').click()
      return expect(demo).toContainText('Your draft is ready.')
    case 'Badge':
      await demo.getByText('Reviewed').click()
      return expect(demo).toContainText('Ready')
    case 'BatchEditor': {
      const title = demo.getByRole('textbox', { name: 'Post 7 — Title' })
      await title.fill('Summer')
      await button('Review changes').click()
      const preview = page.getByRole('dialog', { name: 'Preview changes' })
      await expect(preview).toContainText('Summer')
      await preview.getByRole('button', { name: 'Save changes' }).click()
      await expect(preview).toBeHidden()
      await expect(title).toHaveValue('Summer')
      return expect(button('Review changes')).toBeDisabled()
    }
    case 'Button':
      await button('Add draft (1)').click()
      await expect(button('Add draft (2)')).toBeVisible()
      await page.getByRole('button', { name: 'Reset preview' }).click()
      return expect(button('Add draft (1)')).toBeVisible()
    case 'Checkbox':
      await demo.getByText('Email me weekly').click()
      return expect(demo.getByRole('checkbox')).not.toBeChecked()
    case 'ChoicePicker':
      await demo.getByRole('combobox').fill('ann')
      await demo.getByRole('option', { name: 'Anne' }).click()
      await expect(demo.getByRole('listbox')).toBeHidden()
      return expect(demo.getByRole('combobox')).toHaveValue('Anne')
    case 'DataGrid':
      await button('Title').click()
      return expect(demo.getByRole('cell').first()).toHaveText('Night train')
    case 'Drawer':
    case 'Modal':
      await button('Read draft').press('Enter')
      await expect(page.getByRole('dialog', { name: 'Night train' })).toBeVisible()
      await page.keyboard.press('Escape')
      return expect(button('Read draft')).toBeFocused()
    case 'FileUpload':
      await demo.locator('input[type=file]').setInputFiles({
        name: 'draft.txt', mimeType: 'text/plain', buffer: Buffer.from('Draft'),
      })
      return expect(demo).toContainText('draft.txt')
    case 'Form':
    case 'ProfileForm':
      await text.fill('Anne')
      await text.press('Enter')
      return expect(output).toHaveText('Anne')
    case 'FormField':
      await text.clear()
      return expect(text).toHaveAccessibleDescription('Enter a title.')
    case 'GalleryEditor':
      await button('Move Introduction later').click()
      await button('Save gallery').click()
      await expect(button('Save gallery')).toBeDisabled()
      return expect(demo.getByRole('listitem').first()).toContainText('Chapter one')
    case 'GridLayoutEditor':
      await button('Move down · Title').click()
      return expect(demo.getByRole('listitem').first()).toContainText('Author')
    case 'HtmlEditor':
      await text.fill('<p>Summer</p>')
      await button('Visual editor').click()
      return expect(demo).toContainText('Summer')
    case 'Icon':
      await button('Day').click()
      return expect(button('Night')).toBeVisible()
    case 'IconButton':
      await button('Save for later').click()
      return expect(button('Saved')).toHaveAttribute('aria-pressed', 'true')
    case 'Input':
      await text.fill('Train')
      await expect(text).toHaveAccessibleName('Title')
      return expect(output).toHaveText('5 characters')
    case 'PageHeader':
      await button('Add draft').click()
      return expect(demo).toContainText('3 drafts')
    case 'Panel':
      await demo.getByText('Delivery instructions').press('Enter')
      return expect(demo.getByText('Leave the order at reception.')).toBeVisible()
    case 'RecordActionButton':
      await button('Refresh list').click()
      return expect(demo).toContainText('Already published')
    case 'RichTextEditor':
      await expect(text).toHaveAccessibleName('Article')
      await text.fill('Summer')
      return expect(demo).toContainText('Characters: 6')
    case 'SectionEditor':
      await text.clear()
      await button('Save').click()
      await expect(demo.getByRole('alert')).toHaveText('Enter a note.')
      await text.fill(' Gate 1 ')
      await button('Save').click()
      await expect(text).toHaveValue('Gate 1')
      return expect(button('Save')).toBeDisabled()
    case 'Select':
      await demo.getByRole('combobox').selectOption('published')
      return expect(demo.getByRole('combobox')).toHaveValue('published')
    case 'Shell': {
      await button('Preview full page').press('Enter')
      const back = page.getByRole('button', { name: 'Back to gallery' })
      await expect(back).toBeFocused()
      await back.press('Enter')
      return expect(page.getByLabel('Select a component')).toBeFocused()
    }
    case 'Tabs':
      await demo.getByRole('tab', { name: 'Drafts' }).press('ArrowRight')
      return expect(demo.getByRole('tabpanel')).toContainText('A weekend by the coast')
    case 'Tooltip':
      await button('Refresh').press('Enter')
      return expect(output).toContainText('1')
    case 'TreePicker':
      await button('Browse tree').click()
      await button('Expand Articles').click()
      await demo.getByText('Travel').click()
      await expect(demo.getByRole('tree')).toBeHidden()
      return expect(demo).toContainText('Travel')
    default:
      throw new Error('Missing exercise for ' + name)
  }
}
