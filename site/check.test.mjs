import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { checkPublicCopy, checkPublicFiles } from './public-docs.mjs'

test('public copy covers names, links, metadata, translated captions and the archived demo', () => {
  checkPublicCopy('host', 'Laravel Go admin with an innovative menu and renovations')
  for (const text of ['Nova', '[example](https://filamentphp.com)', '<img alt="HALOGEN">', 'Филамента',
    'https://example.org/Go%41dmin', 'N&#111;va', 'laravel/nova', 'Go-Admin', 'React-admin']) {
    assert.throws(() => checkPublicCopy('example', text), /mentions another panel/)
  }
  const root = mkdtempSync(join(tmpdir(), 'public-copy-'))
  try {
    mkdirSync(join(root, 'preview/demo'), { recursive: true })
    writeFileSync(join(root, 'preview/demo/menu.json'), '{"title":"Filament"}')
    assert.throws(() => checkPublicFiles(root, ['preview'], /\.json$/), /menu\.json:2/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
import { catalog, markdown, read, target } from './content.mjs'
import {
  checkCLIUsage, checkFlintBuildCalls, checkGoContracts, checkInlinePanelMethods,
  checkLink, checkPublicClientFS, checkPublicDocLink, commandSpec, contextFiles,
  examples, references, source, syntax,
} from './check.mjs'

test('links use the rendered GitHub heading and skip literal Markdown', () => {
  const doc = markdown('# Use `New()`\n\n## Start!\n\n## Start!\n\n`[not a link](missing)`\n\n[Go](go.md)')
  assert.deepEqual(doc.headings.map(h => h.id), ['use-new', 'start', 'start-1'])
  assert.deepEqual(doc.links.map(link => link.href), ['go.md'])
  checkLink('docs/index.md', '../examples/starter#run-the-example')
  checkLink('docs/index.md', '../reference/sdk/vue.md#formform')
  checkLink('docs/index.md', '../testdata/docs/office/posts.go#L1-L3')
})

test('SDK reference pages describe the client contract independently of the release channel', () => {
  for (const client of ['react', 'vue']) {
    const page = read('reference/sdk/' + client + '.md')
    assert.ok(page.includes('Package `@assurrussa/flint-' + client + '`, client contract `'))
    assert.ok(page.includes('[SDK guide](../../docs/sdk.md)'))
    assert.doesNotMatch(page, /SDK `\d+\.\d+\.\d+/)
  }
})

test('missing files, invalid anchors and out-of-bounds sources fail', () => {
  for (const path of ['missing.md', 'index.md#missing', '../Makefile#L0', '../Makefile#L9-L2', '../Makefile#L999999']) {
    assert.throws(() => checkLink('docs/index.md', path))
  }
  for (const path of ['..%2f../private', 'file:///etc', '//invalid', '%2fetc', '..\\secrets']) {
    assert.throws(() => target('docs/index.md', path))
  }
})

test('navigation cannot repeat a page under a second heading', () => {
  assert.throws(() => catalog(read('docs/index.md') + '\n- [Again](installation.md)'), /Duplicate/)
})

test('chapter descriptions extend the reading list without changing older editions', () => {
  const source = read('docs/index.md')
  const now = catalog(source)
  const legacy = catalog(source.replace(/^(- .+?\)) — .+$/gm, '$1'))
  assert.deepEqual(legacy.pages, now.pages)
  assert.equal(legacy.groups[0].items[0].summary, '')
  assert(now.groups[0].items[0].summary)
})

test('source examples must stay attached to the right fence and declaration', () => {
  const selector = 'testdata/docs/office/posts.go | func Posts'
  const fence = '<!-- source: ' + selector + ' -->\n```go\n' + source(selector) + '\n```'
  assert.equal(examples(fence), 1)
  assert.equal(examples('```md\n<!-- source: example -->\n```'), 0)
  assert.throws(() => examples(fence.replace('func Posts', 'func Absent')), /Cannot find/)
  assert.throws(() => examples(fence.replace('Posts(', 'Drift(')), /differs/)
  assert.throws(() => examples(fence.replace('-->\n', '-->\n\n')), /Expected/)
  assert.throws(() => examples(fence.slice(0, -4)), /close/)
  assert.throws(() => examples(fence.replace('```go', '```')), /Label/)
})

test('Go, shell and JSON syntax is parsed without executing examples', () => {
  syntax({ language: 'go', code: 'Fields: []Field{},' })
  syntax({ language: 'sh', code: 'exit 70' })
  assert.throws(() => syntax({ language: 'go', code: 'func test() {' }), /go block/)
  assert.throws(() => syntax({ language: 'sh', code: 'if true; then' }), /sh block/)
  assert.throws(() => syntax({ language: 'json', code: '{"missing":}' }), SyntaxError)
})

test('renamed Go symbols and named SDK subpath imports fail', () => {
  const names = new Map([['flint', new Set(['Get'])], ['vue', new Set(['form.Form'])]])
  const code = "import { Form as Input } from '@assurrussa/flint-vue/form'"
  const only = (language, code) => references([{ language, code }], names)
  assert.deepEqual([...only('go', 'flint.Get("a", a)')], ['flint.Get'])
  assert.deepEqual([...only('vue', code)], ['vue.form.Form'])
  const components = code.replace('flint-vue/', 'flint-vue-components/')
  assert.deepEqual([...only('vue', components)], ['vue.form.Form'])
  assert.throws(() => only('vue', components.replace('Form', 'Invented')), /Unknown public/)
  assert.throws(() => only('go', 'flint.Unknown()'), /Unknown public/)
  assert.throws(() => only('vue', code.replace('Form', 'Invented')), /Unknown public/)
})

test('local Playwright reports do not mask an unlisted guide next to the cache', t => {
  const source = realpathSync(mkdtempSync(join(tmpdir(), 'flint-index-')))
  t.after(() => rmSync(source, { recursive: true, force: true }))
  const folder = 'examples/starter'
  const cache = join(source, folder, 'web/.cache/playwright')
  mkdirSync(cache, { recursive: true })
  writeFileSync(join(cache, 'index.html'), '<title>Local report</title>')
  writeFileSync(join(cache, 'error-context.md'), '# Local failure')
  const check = () => contextFiles({ folders: [folder], excludeFolders: [], excludeFiles: [] }, new Set(), source)
  check()
  writeFileSync(join(source, folder, 'web/guide.md'), '# Unlisted guide')
  assert.throws(check, /exclude from Context7: examples\/starter\/web\/guide.md/)
})

test('indexing keeps all public pages and omits historical or internal documents', () => {
  const config = JSON.parse(read('context7.json'))
  const { pages } = catalog()
  contextFiles(config, pages)
  assert.equal(config.branch, 'main')
  assert.equal(config.url, 'https://context7.com/assurrussa/flint')
  assert.match(config.public_key, /^pk_[a-zA-Z0-9_-]+$/)
  assert(!config.disallow && !config.redirect)
  for (const question of JSON.parse(read('testdata/docs/context7.json'))) {
    for (const file of question.from) {
      assert(pages.has(file) && !config.excludeFiles.includes(file.split('/').at(-1)), 'Unpublished evidence ' + file)
    }
  }
  assert.throws(() => contextFiles({ ...config, folders: ['docs'] }, pages), /Missing from/)
  assert.throws(() => contextFiles({ ...config, excludeFiles: [] }, pages), /exclude from/)
})

test('Go contract, CLI flags, inline panel methods, and flintBuild checks reject drift', () => {
  const structs = new Map([
    ['flint.AdminSecurityConfig', new Set(['MFA', 'EmailFactor'])],
    ['flint.PageOptions', new Set(['ID', 'Path', 'Component', 'Title', 'Hidden'])],
  ])
  const panelMethods = new Set(['Records', 'Access', 'Auth', 'Operations', 'Appearance', 'History', 'Inbox', 'Run'])
  checkGoContracts([{ language: 'go', start: 0, code: 'panel.Records().Read(ctx, "products", "1")\n_ = flint.AdminSecurityConfig{MFA: flint.MFARequired}\n_ = flint.PageOptions{ID: "https://example.com", Hidden: true}' }], structs, panelMethods)
  assert.throws(() => checkGoContracts([{ language: 'go', start: 0, code: 'panel.Resources()' }], structs, panelMethods), /panel\.Resources/)
  assert.throws(() => checkGoContracts([{ language: 'go', start: 0, code: '_ = flint.AdminSecurityConfig{RequireMFA: true}' }], structs, panelMethods), /RequireMFA/)
  assert.throws(() => checkGoContracts([{ language: 'go', start: 0, code: '_ = flint.PageOptions{ID: "https://example.com", Menu: true}' }], structs, panelMethods), /Menu/)
  assert.throws(() => checkInlinePanelMethods('Use `panel.AdminAuth()` directly.', panelMethods), /panel\.AdminAuth/)
  assert.throws(() => checkInlinePanelMethods('Use `panel.Resources` directly.', panelMethods), /panel\.Resources/)
  checkInlinePanelMethods('Use `panel.Auth()` directly.', panelMethods)

  checkGoContracts([{
    language: 'go',
    start: 0,
    code: [
      '_ = flint.Model(flint.Resource[Product]{Key: "products"}, )',
      '_ = flint.Model[Product](flint.Resource[Product]{Key: "products"})',
      '_ = flint.New(cfg, flint.Shell(flint.CRUD(p))...)',
      '_ = flint.New(cfg, flint.Dashboard(), flint.Sidebar(), flint.CRUD(p))',
      'laravel.Run(options)',
    ].join('\n'),
  }], structs, panelMethods)
  assert.throws(() => checkGoContracts([{
    language: 'go',
    start: 0,
    code: '_ = flint.Model(flint.Resource[Product]{Key: "products"}, flint.ModelOptions[Product]{})',
  }]), /flint\.Model\(\)/)
  assert.throws(() => checkGoContracts([{
    language: 'go',
    start: 0,
    code: '_ = flint.Model[Product](flint.Resource[Product]{Key: "products"}, policy)',
  }]), /flint\.Model\(\)/)
  assert.throws(() => checkGoContracts([{
    language: 'go',
    start: 0,
    code: '_ = flint.New(cfg, flint.CRUD(p), flint.Shell()...)',
  }]), /flint\.New\(\)/)
  assert.throws(() => checkGoContracts([{
    language: 'go',
    start: 0,
    code: 'return laravel.Run(options)',
  }]), /laravel\.Run\(\)/)

  checkFlintBuildCalls([{ language: 'ts', start: 0, code: "export default defineConfig(() => flintBuild('react', { pagesDir: './pages', cellsDir: './cells' }))" }])
  assert.throws(() => checkFlintBuildCalls([{ language: 'ts', start: 0, code: "export default flintBuild({ pagesDir: './pages' })" }]), /first argument/)
  assert.throws(() => checkFlintBuildCalls([{ language: 'ts', start: 0, code: "export default flintBuild('svelte', {})" }]), /react" or "vue/)
  assert.throws(() => checkFlintBuildCalls([{ language: 'ts', start: 0, code: "export default flintBuild('react', { nonexistentDir: './x' })" }]), /Unknown flintBuild option/)

  const specs = commandSpec()
  assert(specs.has('flint:admin:list') && specs.get('flint:admin:list').has('trashed'))
  assert(specs.get('flint:invitations:recover')?.has('isolated'))
  checkCLIUsage('Run `flint:admin:list`', [{ language: 'sh', start: 0, code: 'go run . flint:admin:list \\\n  --trashed --json' }], specs)
  assert.throws(() => checkCLIUsage('Run `flint:dev:mcp`', [], specs), /Unknown CLI command/)
  assert.throws(() => checkCLIUsage('Run `flint:admin:list`', [{ language: 'sh', start: 0, code: 'go run . flint:admin:list \\\n  --all' }], specs), /Unknown flag --all/)
  assert.throws(() => checkCLIUsage('| `flint:make:relation-manager` | Use `--create` |', [], specs), /Unknown table flag --create/)
})

test('public ClientFS check handles nested braces and rejects missing ClientFS/Vite or maintainers links', () => {
  const nestedOK = [{
    language: 'go',
    start: 0,
    code: 'panel := flint.New(flint.Config{UploadProfiles: map[string]resource.Upload{"img": {Disk: "private"}}, ClientFS: flintreact.FS()})',
  }]
  checkPublicClientFS('docs/installation.md', nestedOK)

  const viteOK = [{
    language: 'go',
    start: 0,
    code: 'panel := flint.New(flint.Config{BasePath: "/admin", Vite: vite.New("flint-ui/react")})',
  }]
  checkPublicClientFS('docs/installation.md', viteOK)

  const nestedMissing = [{
    language: 'go',
    start: 0,
    code: 'panel := flint.New(flint.Config{UploadProfiles: map[string]resource.Upload{"img": {Disk: "private"}}})',
  }]
  assert.throws(() => checkPublicClientFS('docs/installation.md', nestedMissing), /ClientFS or Vite/)

  const nestedFakeKey = [{
    language: 'go',
    start: 0,
    code: 'panel := flint.New(flint.Config{Other: struct{ Vite string }{Vite: "nope"}})',
  }]
  assert.throws(() => checkPublicClientFS('docs/installation.md', nestedFakeKey), /ClientFS or Vite/)

  const optedOut = [{
    language: 'go',
    start: 0,
    code: '// flint-doc:omit-client-fs\npanel := flint.New(flint.Config{BasePath: "/admin"})',
  }]
  checkPublicClientFS('docs/installation.md', optedOut)

  assert.throws(() => checkPublicDocLink('docs/index.md', '../maintainers/releasing.md'), /maintainers\//)
  checkPublicDocLink('CONTRIBUTING.md', 'maintainers/releasing.md')
})
