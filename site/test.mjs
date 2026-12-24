import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { checkPublicCopy, checkPublicFiles } from './public-docs.mjs'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join, resolve } from 'node:path'
import { preview } from './preview.mjs'

const require = createRequire(new URL('../examples/starter/web/package.json', import.meta.url))
const { chromium, webkit, expect } = require('@playwright/test')
const report = process.env.FLINT_REPORT_DIR && join(process.env.FLINT_REPORT_DIR, 'site')
if (report) mkdirSync(report, { recursive: true })
const remote = process.argv.includes('--published')
const local = remote ? null : await preview()
const home = new URL(local?.url || 'https://assurrussa.github.io/flint/')
const options = JSON.parse(readFileSync('.work/main.json'))
const errors = new Set()
const browser = await chromium.launch()
const context = await browser.newContext({ permissions: ['clipboard-read', 'clipboard-write'], locale: 'en-US' })
const page = await context.newPage()
page.setDefaultTimeout(20000)
page.on('pageerror', error => errors.add(error.message))
page.on('console', event => {
  if (event.type() === 'error' || /Hydration.*mismatch/i.test(event.text())) {
    errors.add([event.text(), event.location().url].filter(Boolean).join(' ').slice(0, 300))
  }
})
page.on('response', response => {
  if (response.status() >= 400) errors.add(response.status() + ' ' + response.url())
})

async function snapshot(name, target = page) {
  if (!report) return
  await page.evaluate(() => document.fonts.ready)
  await target.screenshot({ path: join(report, name + '.png'), animations: 'disabled' })
}

function disk(path) {
  const rel = decodeURIComponent(path.slice(home.pathname.length))
  const file = resolve('dist', rel + (path.endsWith('/') ? 'index.html' : ''))
  assert(file.startsWith(resolve('dist') + '/'), path)
  return existsSync(file) ? file : file + '.html'
}

async function response(path) {
  if (!remote) return readFileSync(disk(path), 'utf8')
  const result = await page.request.get(new URL(path, home).href, { timeout: 45000 })
  assert.equal(result.status(), 200, path + ' returned ' + result.status())
  const body = await result.text()
  await result.dispose()
  return body
}

async function audit(version) {
  const { base, ref, routes, ruRoutes = [], localeHomes = [], installation } = JSON.parse(readFileSync('.work/' + version.key + '.json'))
  const allRoutes = [...routes, ...ruRoutes]
  const meta = JSON.parse(await response(base + 'manual.json'))
  assert.equal(meta.ref, ref)
  assert.equal(ref, version.ref)
  assert.equal(meta.channel, version.key)
  assert.equal(meta.installation, installation)
  assert.deepEqual(meta.pages, routes.map(route => route.url))
  const files = new Set([
    base,
    ...localeHomes.map(url => base + url.slice(1)),
    ...allRoutes.map(item => base + item.url.slice(1)),
  ])
  if (version.key === 'main') {
    const sitemap = await response(base + 'sitemap.xml')
    const urls = [...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map(match => match[1])
    assert.deepEqual(urls.sort(), [...files].map(url => 'https://assurrussa.github.io' + url).sort())
  }
  const descriptions = new Map()
  const headings = new Map()
  const links = new Map()
  const resources = new Set()
  let count = 0
  const list = [...files]
  async function worker() {
    for (let path; (path = list.shift());) {
      const html = await response(path)
      checkPublicCopy(path, html)
      const doc = await page.evaluate(markup => {
        const dom = new DOMParser().parseFromString(markup, 'text/html')
        const values = (selector, attr) => [...dom.querySelectorAll(selector)].map(el => el.getAttribute(attr))
        return {
          text: dom.body.textContent,
          ids: values('[id]', 'id'), title: dom.title, h1: dom.querySelectorAll('h1').length,
          answers: [...dom.querySelectorAll('details[lang="ru"]')].map(el => ({
            title: el.querySelector(':scope > summary')?.textContent.trim(),
            body: el.querySelector(':scope > p')?.textContent.trim(),
          })),
          description: dom.querySelector('meta[name=description]')?.content,
          canonical: dom.querySelector('link[rel="canonical"]')?.getAttribute('href'),
          links: values('a[href]', 'href'),
          assets: [...values('img[src],iframe[src],script[src]', 'src'), ...values('link[rel=stylesheet]', 'href')],
        }
      }, html)
      checkPublicCopy(path, doc.text)
      assert.equal(doc.h1, 1, 'Page title missing or repeated ' + path)
      assert.equal(doc.canonical, 'https://assurrussa.github.io' + path, 'Canonical URL for ' + path)
      descriptions.set(path, doc.description)
      const ids = new Set(doc.ids)
      headings.set(path, ids)
      const route = allRoutes.find(item => base + item.url.slice(1) === path)
      if (route && version.key === 'main') {
        assert.equal(doc.answers.length, 0, 'Unexpected inline Russian details block on ' + path)
      }
      for (const id of route?.headings ?? []) if (!ids.has(id)) errors.add('Missing heading ' + path + '#' + id)
      for (const href of doc.links) {
        if (!href || href.startsWith('mailto:')) continue
        const link = new URL(href, new URL(path, home))
        if (link.origin !== home.origin) continue
        count++
        if (files.has(link.pathname)) links.set(link.href, path)
        else resources.add(link.pathname)
      }
      for (const value of doc.assets) {
        if (value.startsWith('data:')) continue
        const asset = new URL(value, new URL(path, home))
        if (asset.origin === home.origin) resources.add(asset.pathname)
      }
    }
  }
  await Promise.all(Array.from({ length: 4 }, worker))
  for (const [href, from] of links) {
    const { pathname, hash } = new URL(href)
    if (hash && !headings.get(pathname).has(decodeURIComponent(hash.slice(1)))) errors.add(from + ' → ' + href)
  }
  // Published bundles can have different content hashes on Linux and macOS.
  // Check the URLs referenced by the actual deployed HTML on a remote run.
  for (const route of allRoutes) resources.add(base + 'markdown/' + route.file)
  const assets = [...resources]
  async function checkAssets() {
    for (let path; (path = assets.shift());) {
      assert(path.startsWith(base), path)
      if (!remote) {
        if (!existsSync(disk(path))) errors.add('Missing site resource ' + path)
        continue
      }
      if (path.endsWith('.md') || path.endsWith('.html')) {
        checkPublicCopy(path, await response(path))
        continue
      }
      const resource = await page.request.head(new URL(path, home).href, { timeout: 45000 })
      if (!resource.ok()) errors.add(resource.status() + ' ' + path)
      await resource.dispose()
    }
  }
  await Promise.all(Array.from({ length: 4 }, checkAssets))
  const index = await response(base + 'llms.txt')
  const search = await response(base + 'search.json')
  checkPublicCopy(base + 'search.json', search)
  checkPublicCopy(base + 'llms.txt', index)
  const entries = JSON.parse(search)
  for (const { url, summary } of entries) {
    const [name, id] = url.split('#')
    const path = base + name.slice(1)
    if (summary) {
      assert.equal(descriptions.get(path), summary, 'Page description for ' + path)
      assert(index.includes('): ' + summary + '\n'), 'Missing chapter summary for ' + path)
    }
    assert(files.has(path) && (!id || headings.get(path).has(id)), 'Invalid search result ' + url)
  }
  const full = await response(base + 'llms-full.txt')
  checkPublicCopy(base + 'llms-full.txt', full)
  for (const item of routes) {
    const url = 'https://assurrussa.github.io' + base + 'markdown/' + item.file
    assert(index.includes('(' + url + ')') && full.includes(url), 'Missing LLM entry ' + url)
  }
  console.log(version.title, files.size, 'HTML pages,', count, 'local links and', resources.size, 'served files')
}

async function open(path, width = 1440, scheme = 'light') {
  await page.emulateMedia({ colorScheme: scheme, reducedMotion: 'reduce' })
  await page.setViewportSize({ width, height: width < 600 ? 844 : 960 })
  const url = new URL(path, home)
  const result = await page.goto(url.href, { waitUntil: 'load', timeout: 45000 })
  assert.equal(result.status(), 200, url.href)
  await expect(page.locator('h1')).toBeVisible()
  await expect(page.locator('.manual-trigger')).toBeEnabled({ timeout: 30000 })
  await page.evaluate(() => document.fonts.ready)
  const layout = await page.evaluate(() => ({
    width: document.documentElement.scrollWidth,
    dark: document.documentElement.classList.contains('dark'),
    images: [...document.images].filter(image => image.complete && !image.naturalWidth).map(image => image.src),
  }))
  if (layout.width > width + 1) errors.add('Overflow ' + layout.width + 'px at ' + width + ' ' + path)
  assert.deepEqual(layout.images, [])
  assert.equal(layout.dark, scheme === 'dark')
}

async function interactive() {
  await open('')
  const install = page.getByRole('button', { name: 'Copy installation command' })
  await install.click()
  await expect(page.getByRole('status')).toContainText('Copied')
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), 'go get github.com/assurrussa/flint@' + options.installation)
  await page.getByRole('button', { name: 'My posts', exact: true }).click()
  await expect(page.locator('.preview-image img')).toHaveAttribute('src', /starter-host-posts-vue/)
  await page.locator('.preview-image').click()
  await expect(page.locator('h1')).toContainText('Standalone forms')
  await page.getByRole('button', { name: 'Copy for AI' }).click()
  await expect(page.locator('.article-tools [role=status]')).toHaveText('Copied')
  assert.match(await page.evaluate(() => navigator.clipboard.readText()), /^# Standalone forms/)
  await page.locator('.vp-doc button.copy').first().click()
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).not.toMatch(/^# Standalone forms/)
  await page.locator('.manual-trigger:visible').first().click()
  await page.locator('.manual-search input').fill('RenderForm')
  const results = page.locator('.manual-search a.result')
  await expect(results.first()).toBeVisible({ timeout: 30000 })
  const modal = page.getByRole('dialog', { name: 'Search documentation' })
  assert(await modal.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  await snapshot('search')
  const href = await results.first().getAttribute('href')
  await results.first().click()
  await page.waitForURL(new URL(href, home).href)
  await expect(page.locator('.vp-doc')).toContainText('RenderForm')
  await page.keyboard.press('Control+k')
  const field = page.getByRole('searchbox', { name: 'Search the manual' })
  await field.fill('FLINT_UNMATCHED_QUERY')
  await expect(page.locator('.manual-search [role=status]')).toContainText('No matches')
  await field.fill('Laravel services')
  await expect(results.first()).toHaveAttribute('href', home.pathname + 'docs/background-operations')
  await expect(results.first()).toContainText('Laravel services')
  await field.fill('Как валидировать форму?')
  await expect(results.first()).toHaveAttribute('href', /\/docs\/(reactive-and-precognition|authorization|forms)(#|$)/)
  await expect(results.first().locator('mark').first()).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  // Visiting a guide must not queue downloads for the rest of the sidebar.
  assert.deepEqual(await page.locator('link[rel="prefetch"]').evaluateAll(links => links.map(link => link.href)), [])
  await context.setOffline(true)
  try {
    await field.fill('Как поставить админку в свой проект?')
    await expect(results.first()).toHaveAttribute('href', home.pathname + 'docs/installation')
    await field.fill('flint:admin:create')
    await expect(results.first()).toHaveAttribute('href', home.pathname + 'docs/cli#manage-administrators')
    await expect(results.first()).toContainText('flint:admin:create EMAIL')
    for (const [query, target] of [
      ['fields.Text', 'go/resource-fields#text'],
      ['flintmcp.Client', 'go/integrations-mcp#client'],
      ['form.Form', 'go/form#form'],
      ['React Form', 'sdk/react#formform'],
      ['Vue Button', 'sdk/vue#button'],
      ['flint.Panel.Run()', 'go/flint#panel'],
    ]) {
      await field.fill(query)
      await expect(results.first()).toHaveAttribute('href', home.pathname + 'reference/' + target)
    }
    await expect(results.first()).toContainText('Run(options')
    await field.fill('How do I restore a deleted post?')
    await expect(results.first()).toHaveAttribute('href', home.pathname + 'docs/authorization#delete-or-restore-a-post')
    await snapshot('question')
  } finally {
    await context.setOffline(false)
  }
  await field.fill('flint.RenderGrid')
  await field.press('ArrowDown')
  await expect(results.first()).toBeFocused()
  await expect(results.first()).toHaveAttribute('href', home.pathname + 'reference/go/flint#rendergrid')
  await page.keyboard.press('Enter')
  await expect(page.locator('h3#rendergrid')).toBeInViewport()
  await open('reference/go/flint')
  await page.getByLabel('Jump to a symbol').selectOption('renderform')
  await page.waitForURL('**/reference/go/flint#renderform')
  await expect(page.locator('h3#renderform')).toBeInViewport()
  await open('docs/forms')
  const group = page.locator('.vp-code-group').first()
  await group.getByText('Vue', { exact: true }).first().click()
  await expect(group.locator('.language-vue')).toBeVisible()
  await group.getByText('React', { exact: true }).first().click()
  await expect(group.locator('.language-tsx')).toBeVisible()
  await open('docs/sdk', 360)
  const command = vueCommand(page)
  const source = await command.locator('pre').textContent()
  await command.locator('button.copy').press('Enter')
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(source.trim())
  await open('docs/ui-components#try-a-draft-list')
  const draftBox = page.locator('.draft-demo:not(.component-demo)')
  const draft = page.frameLocator('iframe[title="Post drafts"]')
  for (const client of ['React', 'Vue']) {
    await draftBox.getByRole('button', { name: client, exact: true }).click()
    await expect(draftBox.locator('iframe')).toHaveAttribute('src', new RegExp('/' + client.toLowerCase() + '/'))
    await expect(draft.locator('html')).toHaveAttribute('data-theme', client === 'React' ? 'light' : 'dark')
    const field = draft.getByRole('textbox', { name: 'Post title' })
    await field.fill('A draft in ' + client)
    await field.press('Enter')
    await expect(draft.getByRole('cell', { name: 'A draft in ' + client })).toBeVisible()
    await expect(draftBox.locator('a')).toHaveAttribute('href', '#' + client.toLowerCase())
    await page.locator('.VPSwitchAppearance:visible').first().click()
    await expect(draft.locator('html')).toHaveAttribute('data-theme', client === 'React' ? 'dark' : 'light')
    await expect(draft.getByRole('cell', { name: 'A draft in ' + client })).toBeVisible()
    await snapshot('draft-' + client.toLowerCase())
  }
  await open('docs/ui-components')
  const gallery = page.frameLocator('iframe[title="Flint component gallery"]')
  for (const client of ['React', 'Vue']) {
    await page.locator('.component-demo').getByRole('button', { name: client, exact: true }).click()
    const link = page.locator('.component-demo a')
    await expect(link).toHaveAttribute('href', new RegExp('/' + client.toLowerCase() + '/gallery/index.html$'))
    await expect(gallery.locator('html')).toHaveAttribute('data-theme-mode', client === 'React' ? 'light' : 'dark')
    await gallery.getByRole('button', { name: 'Add draft (1)' }).click()
    await expect(gallery.locator('.flint-gallery')).toHaveCount(0)
    await gallery.getByRole('tab', { name: client === 'Vue' ? 'React' : 'Vue', exact: true }).click()
    await page.locator('.VPSwitchAppearance:visible').first().click()
    await expect(gallery.locator('html')).toHaveAttribute('data-theme-mode', client === 'React' ? 'dark' : 'light')
    await expect(gallery.getByRole('button', { name: 'Add draft (2)' })).toBeVisible()
    await snapshot('gallery-' + client.toLowerCase())
  }
  if (options.versions.length > 1) {
    await open('docs/installation#add-flint-to-your-laravel-go-app')
    const selector = page.getByLabel('Documentation version', { exact: true })
    await selector.selectOption(options.versions[1].key)
    await page.waitForURL(new URL(options.versions[1].base + 'docs/installation#add-flint-to-your-laravel-go-app', home).href)
    await expect(page.locator('.snapshot-note')).toBeVisible()
    await expect(page.locator('.article-tools a').first()).toHaveAttribute('href', new RegExp('/' + options.versions[1].ref + '/'))
    await expect(page.locator('#add-flint-to-your-laravel-go-app')).toBeInViewport()
    await snapshot('archive')
    await selector.selectOption('main')
    await page.waitForURL(new URL('docs/installation#add-flint-to-your-laravel-go-app', home).href)
  }
  console.log('PASS search, copy, API navigation, versions, code tabs and React/Vue examples')
}

async function context7Questions() {
  const cases = JSON.parse(readFileSync('../testdata/docs/context7.json'))
  await open('docs/context7#choose-a-question')
  const box = page.getByRole('region', { name: 'Context7 questions' })
  const topic = box.getByLabel('Topic')
  const language = box.getByLabel('Answer in')
  const button = box.getByRole('button', { name: 'Copy prompt' })
  await expect(topic.locator('option')).toHaveCount(cases.length)
  await context.setOffline(true)
  try {
    for (const item of cases) {
      await topic.selectOption(item.id)
      if (item.lookup && item.lookup !== item.en) {
        await expect(box.locator('.question')).toHaveText(item.en)
        await expect(box.locator('.question')).toHaveAttribute('lang', 'en')
      } else {
        await expect(box.locator('.question')).toHaveCount(0)
      }
      const route = options.routes.find(entry => entry.file === item.from[0])
      if (item.section) assert(route.headings.includes(item.section), 'Invalid guide section for ' + item.id)
      const href = home.pathname + route.url.slice(1) + (item.section ? '#' + item.section : '')
      await expect(box.getByRole('link')).toHaveAttribute('href', href)
      const { exampleLanguage = 'Go', lookupLanguage = exampleLanguage } = item
      await expect(box.locator('.prompt')).toHaveText([
        'Use Context7 /assurrussa/flint for Laravel Go.',
        'Search in English.' + (lookupLanguage ? ' Prefer ' + lookupLanguage + ' examples.' : ''),
        item.lookup ?? item.en, 'Answer in English and cite the Flint guide.',
      ].join('\n'))
    }
    await language.selectOption('Russian')
    for (const item of cases) {
      await topic.selectOption(item.id)
      await expect(box.locator('.question')).toHaveText(item.ru)
      await expect(box.locator('.question')).toHaveAttribute('lang', 'ru')
      await expect(box.locator('.prompt')).toContainText('Answer in Russian and cite the Flint guide.')
    }
    await language.selectOption('English')
    await topic.selectOption('row-actions')
    await button.click()
    await expect(box.getByRole('status')).toHaveText('Copied')
    const text = await page.evaluate(() => navigator.clipboard.readText())
    assert.equal(text, await box.locator('.prompt').textContent())
    await language.selectOption('Russian')
    await expect(box.locator('.question')).toHaveText(cases.find(item => item.id === 'row-actions').ru)
    await expect(box.locator('.question')).toHaveAttribute('lang', 'ru')
    await expect(box.getByRole('status')).toBeEmpty()
    await button.click()
    await expect(box.getByRole('status')).toHaveText('Copied')
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), text.replace('Answer in English', 'Answer in Russian'))
    await language.selectOption('English')
    await box.evaluate(el => el.scrollIntoView({ block: 'center' }))
    await snapshot('context7', box)
  } finally {
    await context.setOffline(false)
  }
  await box.getByRole('link').click()
  await expect(page.locator('#offer-row-actions')).toBeInViewport()
  await page.locator('.VPNavBarTranslations button').first().hover()
  const ruLink = page.locator('.VPNavBarTranslations a[lang="ru-RU"]').first()
  await expect(ruLink).toBeVisible()
  await ruLink.click()
  await expect(page).toHaveURL(new URL('ru/docs/grids', home).href)
  await expect(page.locator('h1')).toContainText('DataGrid')
  await page.locator('.VPNavBarTranslations button').first().hover()
  await page.locator('.VPNavBarTranslations a[lang="en-US"]').first().click()
  await expect(page).toHaveURL(new URL('docs/grids', home).href)
  // Verify legacy URL redirect works
  await page.goto(new URL('docs/relation-forms', home).href, { waitUntil: 'load', timeout: 45000 })
  await expect(page).toHaveURL(new RegExp(home.pathname.replaceAll('/', '\\/') + 'docs\\/relations(#|$)'))
  await expect(page.locator('h1')).toBeVisible()
  console.log('PASS', cases.length, 'Context7 searches, 1-to-1 EN/RU switcher, legacy redirect and offline copy')
}

async function staticExamples() {
  const reader = await browser.newPage({ javaScriptEnabled: false })
  try {
    await reader.goto(new URL('docs/forms', home).href)
    const group = reader.locator('.vp-code-group').first()
    for (const [label, show, hide] of [['Vue', 'vue', 'tsx'], ['React', 'tsx', 'vue']]) {
      await group.getByText(label, { exact: true }).first().click()
      await expect(group.locator('.language-' + show)).toBeVisible()
      await expect(group.locator('.language-' + hide)).toBeHidden()
      await expect(group.locator('button.copy:visible')).toHaveCount(0)
    }
    console.log('PASS React and Vue code tabs without JavaScript')
  } finally {
    await reader.close()
  }
}

function vueCommand(view) {
  return view.locator('.language-sh').filter({ hasText: '--client=vue' }).first()
}

async function mobile(engine) {
  const phone = await engine.launch()
  try {
    const view = await phone.newPage({
      hasTouch: true, isMobile: true, viewport: { width: 375, height: 812 }, colorScheme: 'dark', reducedMotion: 'reduce',
    })
    view.on('pageerror', error => errors.add(error.message))
    await view.goto(new URL('docs/installation', home).href)
    await expect(view.locator('.manual-trigger')).toBeEnabled({ timeout: 30000 })
    await view.locator('.VPLocalNav .menu').tap()
    await view.getByRole('link', { name: 'Your first panel', exact: true }).first().tap()
    await expect(view.locator('h1')).toHaveText('Your first panel')
    await view.locator('.VPNavBarHamburger').tap()
    await expect(view.getByLabel('Mobile documentation version')).toBeVisible()
    await view.locator('.VPNavBarHamburger').tap()
    await view.locator('.manual-trigger:visible').first().tap()
    await view.locator('.manual-search input').fill('RenderGrid')
    await expect(view.locator('a.result').first()).toBeVisible({ timeout: 30000 })
    assert.equal(await view.evaluate(() => document.documentElement.scrollWidth), 375)
    const modal = view.getByRole('dialog', { name: 'Search documentation' })
    assert(await modal.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    if (report) await view.screenshot({ path: join(report, engine.name() + '-search.png'), animations: 'disabled' })
    await view.locator('.manual-search input').fill('Как добавить отдельную форму без регистрации CRUD?')
    await expect(view.locator('a.result').first()).toHaveAttribute('href', /\/docs\/(forms|grids)(#|$)/)
    assert(await modal.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    await view.keyboard.press('Escape')
    await expect(modal).toBeHidden()
    await view.goto(new URL('docs/sdk', home).href)
    await expect(view.locator('.manual-trigger')).toBeEnabled({ timeout: 30000 })
    const command = vueCommand(view)
    const copy = command.locator('button.copy')
    await expect(copy).toHaveCSS('opacity', '1')
    await command.locator('pre').evaluate(el => { el.scrollLeft = el.scrollWidth })
    await copy.tap()
    await expect(copy).toHaveClass(/copied/)
    assert(await command.evaluate(el => {
      const pre = el.querySelector('pre')
      const button = el.querySelector('button.copy').getBoundingClientRect()
      const line = pre.querySelector('.line').getBoundingClientRect()
      return pre.scrollLeft > 0 && line.right <= pre.getBoundingClientRect().right && button.bottom <= line.top
    }), 'The copy button must leave the end of a scrolled command readable')
    if (report) await command.screenshot({ path: join(report, engine.name() + '-code-copy.png'), animations: 'disabled' })
    await view.goto(new URL('docs/ui-components#try-a-draft-list', home).href)
    await expect(view.locator('.manual-trigger')).toBeEnabled({ timeout: 30000 })
    const mobileDraft = view.locator('.draft-demo:not(.component-demo)')
    await mobileDraft.locator('button').last().tap()
    const frame = view.frameLocator('iframe[title="Post drafts"]')
    await expect(mobileDraft.locator('iframe')).toHaveAttribute('src', /\/vue\//)
    await expect(frame.locator('html')).toHaveAttribute('data-theme', 'dark')
    const field = frame.getByRole('textbox', { name: 'Post title' })
    await field.fill('Mobile post')
    await frame.getByRole('button', { name: 'Add draft' }).tap()
    await expect(frame.getByRole('cell', { name: 'Mobile post' })).toBeVisible()
    if (report) await view.screenshot({ path: join(report, engine.name() + '-mobile.png'), animations: 'disabled' })
    await view.goto(new URL('docs/ui-components', home).href)
    await expect(view.locator('.manual-trigger')).toBeEnabled({ timeout: 30000 })
    await view.locator('.component-demo button').last().tap()
    const gallery = view.frameLocator('iframe[title="Flint component gallery"]')
    await expect(gallery.getByRole('tab', { selected: true })).toHaveText('Vue')
    await gallery.getByRole('button', { name: 'Add draft (1)' }).tap()
    await gallery.getByRole('tab', { name: 'React', exact: true }).tap()
    await expect(gallery.getByRole('button', { name: 'Add draft (2)' })).toBeVisible()
    await expect(gallery.locator('.flint-example-nav')).toBeHidden()
    await expect(gallery.locator('.flint-gallery')).toHaveCount(0)
    assert(await gallery.locator('html').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    if (report) await view.screenshot({ path: join(report, engine.name() + '-gallery.png'), animations: 'disabled' })
    await view.goto(new URL('docs/context7#choose-a-question', home).href)
    const box = view.getByRole('region', { name: 'Context7 questions' })
    await box.getByLabel('Topic').selectOption('independent-mfa')
    await expect(box.locator('.prompt')).toContainText('adminauth.Config.Security')
    assert(await box.locator('select,button,a').evaluateAll(controls =>
      controls.length === 4 && controls.every(el => el.getBoundingClientRect().height >= 44)))
    assert(await box.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    await box.evaluate(el => el.scrollIntoView({ block: 'center' }))
    if (report) await view.screenshot({ path: join(report, engine.name() + '-context7.png'), animations: 'disabled' })
    await box.getByLabel('Answer in').selectOption('Russian')
    await expect(box.locator('.question')).toHaveAttribute('lang', 'ru')
    assert(await box.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    await view.evaluate(() => Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true }))
    await box.getByRole('button', { name: 'Copy prompt' }).tap()
    await expect(box.getByRole('status')).toContainText('copy it manually')
    console.log('PASS', engine.name(), 'touch navigation, search, code copy and draft')
  } finally {
    await phone.close()
  }
}

try {
  const head = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim()
  const channels = [{ key: 'main', title: 'Main', ref: head }, ...JSON.parse(readFileSync('versions.json'))]
  assert.deepEqual(options.versions.map(({ key, title, ref }) => ({ key, title, ref })), channels)
  if (!remote) {
    const count = checkPublicFiles('dist', ['.'], /\.(?:html|json|md|txt|xml|svg|js|css)$/)
    console.log('Checked public text and metadata in', count, 'site files')
  }
  for (const version of options.versions) await audit(version)
  if (errors.size) console.error([...errors].slice(0, 15))
  for (const [width, theme] of [[320, 'light'], [390, 'dark'], [768, 'light'], [1024, 'dark'], [1440, 'light'], [1440, 'dark'], [2560, 'light']]) {
    for (const [name, path] of [['home', ''], ['guide', 'docs/installation'], ['api', 'reference/go/flint']]) {
      await open(path, width, theme)
      await snapshot([name, width, theme].join('-'))
    }
  }
  await staticExamples()
  await interactive()
  await context7Questions()
  await mobile(chromium)
  if (process.argv.includes('--webkit')) await mobile(webkit)
  assert.deepEqual([...errors].slice(0, 25), [])
  if (report) writeFileSync(join(report, 'revision.txt'), options.ref + '\n')
  console.log('PASS 21 responsive screens with system light/dark mode')
} finally {
  await browser.close()
  local?.server.close()
}
