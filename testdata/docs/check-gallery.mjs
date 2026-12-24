import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { copyFile, mkdir, readdir, readFile, symlink, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { join } from 'node:path'

const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium, expect } = require('@playwright/test')
const [, , origin, work] = process.argv
const copies = new Map()
const portableComponents = ['Form', 'Wizard', 'DataGrid']
const report = process.env.FLINT_REPORT_DIR
if (report) await mkdir(join(report, 'gallery'), { recursive: true })
const directory = new URL('../../ui/src/shared/examples/', import.meta.url)
const names = (await readdir(directory)).filter(file => file.endsWith('.tsx')).map(file => file.slice(0, -4)).sort()

const browser = await chromium.launch()
try {
  for (const client of ['react', 'vue']) {
    await testInline(client)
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
      await expect(page.locator('.flint-gallery')).toBeVisible()
      await expect(source.getByRole('tab', { selected: true })).toHaveText(client === 'vue' ? 'Vue' : 'React')
      assert.deepEqual(await select.locator('option').allTextContents(), names)
      await page.evaluate(() => document.fonts.ready)
      if (report) await page.screenshot({ path: join(report, 'gallery', client + '-' + width + '.png') })
      for (const name of names) {
        try {
          await select.selectOption({ label: name })
          const demo = page.locator('[data-example="' + name + '"]')
          await expect(demo).toBeVisible()
          const packagePicker = source.getByLabel('Example package')
          const portable = portableComponents.includes(name)
          await expect(packagePicker).toHaveCount(portable ? 1 : 0)
          if (report && name === 'Form') {
            await source.getByRole('tab', { selected: true }).press(client === 'react' ? 'Home' : 'End')
            await packagePicker.selectOption('standalone')
            await expect(code).toContainText('@assurrussa/flint-' + client + '-components/form')
            await demo.getByRole('textbox').fill('Weekend in Kyoto')
            await page.evaluate(() => window.scrollTo(0, 0))
            await page.screenshot({ path: join(report, 'gallery', client + '-form-' + width + '.png'), animations: 'disabled' })
            await packagePicker.selectOption('panel')
            await demo.getByRole('textbox').clear()
          }
          if (width === 1280) {
            for (const [key, extension] of [['Home', '.tsx'], ['End', '.vue']]) {
              await source.getByRole('tab', { selected: true }).press(key)
              const expected = await readFile(new URL(name + extension, directory), 'utf8')
              await expect.poll(() => code.textContent()).toBe(expected)
              await copy.click()
              await expect(source.getByRole('status')).toHaveText('Code copied')
              const full = await page.evaluate(() => window.copied)
              assert.equal(full, expected)
              if (portable) {
                const framework = key === 'Home' ? 'react' : 'vue'
                copies.set('panel/' + name + extension, full)
                await packagePicker.focus()
                await packagePicker.selectOption('standalone')
                await expect(packagePicker).toBeFocused()
                await expect(source.getByRole('status')).toBeEmpty()
                await copy.press('Enter')
                await expect(source.getByRole('status')).toHaveText('Code copied')
                const snippet = await page.evaluate(() => window.copied)
                const pkg = '@assurrussa/flint-' + framework
                assert.equal(snippet, expected.replaceAll(pkg + '/', pkg + '-components/'))
                copies.set('standalone/' + name + extension, snippet)
                await packagePicker.selectOption('panel')
              }
            }
            await exercise(page, name)
          } else if (portable) {
            if (name === 'Form') await demo.getByRole('textbox').fill('Retain my title')
            await packagePicker.focus()
            await packagePicker.selectOption({ label: 'Standalone components' })
            await expect(packagePicker).toHaveValue('standalone')
            await expect(packagePicker).toBeFocused()
            await expect(code).toContainText('-components/')
            if (name === 'Form') await expect(demo.getByRole('textbox')).toHaveValue('Retain my title')
            await packagePicker.press('Tab')
            await expect(source.getByRole('tab', { selected: true })).toBeFocused()
            await page.keyboard.press('Shift+Tab')
            await expect(packagePicker).toBeFocused()
            await packagePicker.selectOption({ label: 'Panel SDK' })
            await expect(packagePicker).toHaveValue('panel')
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
  if (work) await testConsumers(browser)
} finally {
  await browser.close()
}

// Hold the background import. A slow or unavailable catalogue must not block
// the first example, reset its draft or override the latest selection.
async function testInline(client) {
  const page = await browser.newPage({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true })
  page.setDefaultTimeout(5000)
  const select = page.getByLabel('Select a component')
  const draft = count => page.getByRole('button', { name: 'Add draft (' + count + ')' })
  const catalog = '**/exampleCatalog-*.js'
  const gate = Promise.withResolvers()
  const scripts = []
  page.on('request', request => {
    if (request.resourceType() === 'script') scripts.push(request.url())
  })
  await page.route(catalog, async route => {
    await gate.promise
    await route.continue()
  })
  try {
    const requested = page.waitForRequest(catalog)
    await page.goto(origin + '/' + client + '/gallery/inline.html', { waitUntil: 'domcontentloaded' })
    await draft(1).tap()
    await expect(draft(2)).toBeVisible()
    await requested
    await expect(page.locator('.flint-gallery')).toHaveCount(0)
    assert(scripts.length <= 6, scripts.join('\n'))
    assert(!scripts.some(url => /richtext-tiptap|markdown-editor|code-editor/.test(url)))
    const language = client === 'react' ? 'Vue' : 'React'
    const sourceTab = page.getByRole('tab', { name: language, exact: true })
    await sourceTab.tap()
    await select.selectOption('DataGrid')
    await expect(page.getByText('Loading…', { exact: true })).toBeVisible()
    await select.selectOption('Button')
    await draft(1).tap()
    await expect(sourceTab).toHaveAttribute('aria-selected', 'true')
    gate.resolve()
    await select.selectOption('Form')
    const title = page.getByRole('textbox', { name: 'Post title' })
    await title.fill('Retained')
    await page.getByLabel('Example package').selectOption('standalone')
    await expect(title).toHaveValue('Retained')
    await expect(sourceTab).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('.flint-example-source code')).toContainText('flint-' + language.toLowerCase() + '-components/form')
    assert.equal(scripts.filter(url => url.includes('exampleCatalog-')).length, 1)
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1))

    await page.route(catalog, route => route.abort())
    await page.reload({ waitUntil: 'domcontentloaded' })
    await select.selectOption('Form')
    await expect(page.getByText('Could not load the examples. Reload the page.')).toBeVisible()
    await select.selectOption('Button')
    await draft(1).tap()
    await expect(draft(2)).toBeVisible()
    console.log('PASS', client, 'inline gallery, delayed and unavailable examples')
  } finally {
    gate.resolve()
    await page.close()
  }
}

// Each app resolves one extracted archive with no source aliases. Keep the
// copied examples on stock Vite, separate from the full SDK dialog tests.
async function testConsumers(browser) {
  assert.equal(copies.size, portableComponents.length * 2 * 2) // two packages, two clients
  const tools = join(work, 'node_modules/.bin')
  for (const target of ['standalone', 'panel', 'dialogs']) {
    for (const client of ['react', 'vue']) {
      const id = target + '-' + client
      const app = join(work, id)
      const scope = 'node_modules/@assurrussa'
      const pkg = 'flint-' + client + (target === 'standalone' ? '-components' : '')
      await mkdir(join(app, scope), { recursive: true })
      await symlink(join(work, 'app', scope, pkg), join(app, scope, pkg), 'dir')
      for (const file of ['tsconfig.json', 'vite.config.mjs']) {
        await copyFile(join(work, 'app', file), join(app, file))
      }
      const react = client === 'react'
      const entry = react ? 'main.tsx' : 'main.ts'
      const imports = react ? "import { createRoot } from 'react-dom/client'" : "import { createApp } from 'vue'"
      const lines = [imports]
      const dialogs = target === 'dialogs'
      const components = dialogs ? ['Dialogs'] : portableComponents
      if (dialogs) {
        await writeFile(join(app, 'vite.config.mjs'), `
          import { flintBuild } from '@assurrussa/${pkg}/build'
          export default flintBuild('${client}', { entry: './index.html' })
        `)
      }
      for (const component of components) {
        const file = component + (react ? '.tsx' : '.vue')
        if (dialogs) await copyFile(new URL(file, import.meta.url), join(app, file))
        else await writeFile(join(app, file), copies.get(target + '/' + file))
        lines.push("import " + component + " from './" + component + (react ? "'" : ".vue'"))
        lines.push(react ? "createRoot(document.getElementById('" + component + "')!).render(<" + component + " />)"
          : "createApp(" + component + ").mount('#" + component + "')")
      }
      await writeFile(join(app, entry), lines.join('\n'))
      await writeFile(join(app, 'index.html'), '<!doctype html><meta name="viewport" content="width=device-width">' +
        components.map(name => `<div data-example="${name}" id="${name}"></div>`).join('') +
        '<script type="module" src="./' + entry + '"></script>')
      const opts = { cwd: app, stdio: 'inherit' }
      execFileSync(join(tools, 'vue-tsc'), ['--noEmit'], opts)
      execFileSync(join(tools, 'vite'), ['build', '--base', './', '--outDir', join(work, 'dist', id), '--emptyOutDir'], opts)
      const page = await browser.newPage({ viewport: { width: 320, height: 640 } })
      await page.goto(origin + '/' + id + '/')
      if (dialogs) await testDialogs(page)
      else for (const component of components) await exercise(page, component)
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      await page.close()
      console.log('PASS', id, dialogs ? 'Modal and Drawer focus' : 'copied Form, Wizard and DataGrid')
    }
  }
}

async function testDialogs(page) {
  const button = name => page.getByRole('button', { name, exact: true })
  for (const name of ['Modal', 'Drawer']) {
    const opener = button(name)
    const note = page.getByRole('textbox', { name: 'Note', exact: true })
    await page.reload()
    await opener.press('Enter')
    await opener.evaluate(el => el.addEventListener('focus', () => {
      el.dataset.returns = String(Number(el.dataset.returns ?? 0) + 1)
    }))
    await note.focus()
    await page.keyboard.type('Notes')
    await expect(note).toHaveValue('Notes')
    await expect(note).toBeFocused()
    await expect(opener).not.toHaveAttribute('data-returns')
    await note.press('Escape')
    await expect(opener).toBeFocused()
    await expect(opener).toHaveAttribute('data-returns', '1')

    for (const exit of ['Escape', 'Unmount']) {
      await page.reload()
      await opener.press('Enter')
      await button('Remove opener').click()
      await expect(opener).toHaveCount(0)
      if (exit === 'Escape') await page.keyboard.press('Escape')
      else await button('Unmount').click()
      await expect(button('Return to list')).toBeFocused()
    }
  }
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
    case 'Card':
      await expect(demo).toContainText('API status')
      return expect(button('Inspect')).toBeVisible()
    case 'Chart':
      await expect(demo.locator('svg').first()).toBeVisible()
      await button('30d').click()
      return expect(button('30d')).toHaveAttribute('aria-pressed', 'true')
    case 'Checkbox':
      await demo.getByText('Email me weekly').click()
      return expect(demo.getByRole('checkbox')).not.toBeChecked()
    case 'ChoicePicker':
      await demo.getByRole('combobox').fill('ann')
      await demo.getByRole('option', { name: 'Anne' }).click()
      await expect(demo.getByRole('listbox')).toBeHidden()
      return expect(demo.getByRole('combobox')).toHaveValue('Anne')
    case 'CodeEditor':
      await button('Highlight').click()
      await expect(button('Highlight')).toHaveAttribute('aria-pressed', 'true')
      return expect(demo.locator('.flint-code-preview')).toContainText('"strict"')
    case 'ColorField': {
      const hex = demo.locator('input[type="text"]')
      await hex.fill('#0f766e')
      return expect(hex).toHaveValue('#0f766e')
    }
    case 'Columns':
      await expect(demo).toContainText('Revenue')
      return expect(demo).toContainText('$42,800')
    case 'DataGrid':
      await button('Title').click()
      return expect(demo.getByRole('cell').first()).toHaveText('Night train')
    case 'DescriptionList':
      await expect(demo).toContainText('#1042')
      return expect(demo).toContainText('Paid')
    case 'Drawer':
    case 'Modal':
      await button('Read draft').press('Enter')
      await expect(page.getByRole('dialog', { name: 'Night train' })).toBeVisible()
      await page.keyboard.press('Escape')
      return expect(button('Read draft')).toBeFocused()
    case 'DropdownMenu':
      await button('Order actions').click()
      await page.getByRole('menuitem', { name: 'Export CSV' }).click()
      return expect(demo).toContainText('Selected: Export CSV')
    case 'EmptyState':
      await expect(demo).toContainText('No shipments yet')
      return expect(button('New shipment')).toBeVisible()
    case 'FieldRenderer':
      await expect(text).toHaveValue('Launch checklist')
      await text.fill('Release checklist')
      return expect(text).toHaveValue('Release checklist')
    case 'FileUpload':
      await demo.locator('input[type=file]').setInputFiles({
        name: 'draft.txt', mimeType: 'text/plain', buffer: Buffer.from('Draft'),
      })
      return expect(demo).toContainText('draft.txt')
    case 'Wizard':
      await text.fill('Canal Hall')
      await button('Next').click()
      await expect(demo.getByText('Canal Hall', { exact: true })).toBeVisible()
      await button('Back').click()
      await expect(text).toHaveValue('Canal Hall')
      await button('Next').click()
      await button('Confirm').click()
      return expect(output).toHaveText('Confirmed Canal Hall')
    case 'Form':
      await text.press('Enter')
      await expect(text).toHaveAccessibleDescription('Enter a title.')
      await expect(text).toBeFocused()
      await text.fill('  Anne  ')
      await text.press('Enter')
      await expect(demo.getByText('Enter a title.')).toHaveCount(0)
      return expect(output).toHaveText('Anne')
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
    case 'JSONRepeaterField':
      await expect(demo.getByRole('textbox').first()).toHaveValue('Starter kit')
      await button('+ Add item').click()
      return expect(demo.getByRole('textbox')).toHaveCount(2)
    case 'KeyValueField':
      await expect(demo.getByRole('textbox').first()).toHaveValue('region')
      await button('+ Add pair').click()
      return expect(demo.getByRole('textbox')).toHaveCount(4)
    case 'MarkdownEditor':
      await button('Preview').click()
      await expect(button('Preview')).toHaveAttribute('aria-pressed', 'true')
      return expect(demo.locator('.flint-md-preview')).toContainText('Release notes')
    case 'MetricCard':
      await expect(demo).toContainText('Monthly revenue')
      return expect(demo).toContainText('$48,200')
    case 'PageHeader':
      await button('Add draft').click()
      return expect(demo).toContainText('3 drafts')
    case 'Panel':
      await demo.getByText('Delivery instructions').press('Enter')
      return expect(demo.getByText('Leave the order at reception.')).toBeVisible()
    case 'Popover':
      await button('Quick filters').click()
      await expect(demo).toContainText('Filter orders by warehouse')
      await page.keyboard.press('Escape')
      return expect(demo.getByText('Filter orders by warehouse')).toBeHidden()
    case 'Rating': {
      const initial = demo.getByRole('radio', { name: '3 out of 5' })
      const next = demo.getByRole('radio', { name: '4 out of 5' })
      const dialog = page.getByRole('dialog', { name: 'Rate 4?' })
      await expect(initial).toBeChecked()
      await initial.press('ArrowRight')
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(initial).toBeChecked()
      await next.click()
      await dialog.getByRole('button', { name: 'Confirm rating' }).click()
      return expect(next).toBeChecked()
    }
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
    case 'SelectionForm': {
      const services = demo.getByRole('listbox', { name: 'Services' })
      await text.fill('Order')
      await services.selectOption(['delivery', 'setup'])
      await button('Save draft').click()
      await expect(output).toHaveText('Order · delivery · setup')
      await services.selectOption(['setup'])
      await button('Save draft').click()
      return expect(output).toHaveText('Order · setup')
    }
    case 'RowActions': {
      await button('Row actions').click()
      await expect(demo.getByRole('button', { name: 'Archive' })).toBeVisible()
      return page.keyboard.press('Escape')
    }
    case 'Shell': {
      await button('Preview full page').press('Enter')
      const back = page.getByRole('button', { name: 'Back to gallery' })
      await expect(back).toBeFocused()
      await back.press('Enter')
      return expect(page.getByLabel('Select a component')).toBeFocused()
    }
    case 'Skeleton':
      return expect(demo.locator('.flint-skeleton')).toHaveCount(4)
    case 'Stack':
      await expect(demo).toContainText('Pending')
      return expect(demo).toContainText('Published')
    case 'Tabs':
      await demo.getByRole('tab', { name: 'Drafts' }).press('ArrowRight')
      return expect(demo.getByRole('tabpanel')).toContainText('A weekend by the coast')
    case 'TagsField': {
      const input = demo.locator('input[type="text"]')
      await expect(demo).toContainText('release')
      await input.fill('beta')
      await input.press('Enter')
      return expect(demo).toContainText('beta')
    }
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
