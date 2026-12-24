import assert from 'node:assert/strict'
import test from 'node:test'
import { commandNames } from './check.mjs'
import { catalog, markdown, read, ruCatalog } from './content.mjs'
import { search, sections } from './search.mjs'

const text = '# flint\n\nFlint uses RenderGrid\n\n## Functions\n\n### RenderForm\n\n[Source](../forms.go)\n\n```go\nfunc RenderForm()\n```\n\n### RenderGrid\n\nSearch'
const entries = sections('/reference/go/flint', text, markdown(text).headings)

test('Russian quick answers keep markup out of search excerpts', () => {
  const source = '# Details\n\n<details lang="ru">\n<summary>Как вернуть пост</summary>\n\nИспользуйте `restore`.\n\n</details>'
  const [section] = sections('/guide', source, markdown(source).headings)
  assert.equal(section.body, 'Как вернуть пост Используйте restore.')
})

test('search selects the correct local anchor for symbols, including qualified Go names', () => {
  const [item] = search(entries, 'flint.RenderForm')
  assert.equal(item.url, '/reference/go/flint#renderform')
  assert.equal(item.group, 'flint › Functions')
  assert.equal(item.excerpt, 'Source func RenderForm()')
  assert.equal(search(entries, 'rendergrid')[0].title, 'RenderGrid')
  assert.deepEqual(search(entries, 'Functions Grid').map(x => x.title), ['RenderGrid'])
})

test('empty and missing queries have no results and terms are literal', () => {
  for (const value of [' ', '.', 'NotHere', '.*', '(.+)+']) assert.deepEqual(search(entries, value), [])
  assert.equal(search(entries, 'RenderForm()').length, 1)
  assert.equal(search(entries, 'flint').length, 1)
})

test('local search uses chapter summaries and falls back to the original body for archived editions', () => {
  const chapter = { title: 'Personal workspace', summary: 'Choose a theme and language.' }
  const source = '# Workspace\n\nRead about preferences.\n\n## Drafts\n\nEdit a draft.'
  const headings = markdown(source).headings
  const current = sections('/workspace', source, headings, chapter)
  assert.equal(search(current, 'Как сменить тему?')[0].excerpt, chapter.summary)
  const noIntro = sections('/workspace', '# Workspace', markdown('# Workspace').headings, chapter)
  assert.equal(search(noIntro, 'workspace')[0].excerpt, chapter.summary)
  assert.equal(search(current, 'preferences')[0].excerpt, 'Read about preferences.')
  assert.equal(search(current, 'draft')[0].url, '/workspace#drafts')
  assert.deepEqual(search(sections('/workspace', source, headings), 'theme'), [])
  assert.equal(search(entries, 'flint.RenderForm()')[0].title, 'RenderForm')
  const formatted = '# Posts\n\nOpen **Trash** and choose `Restore`.'
  const article = sections('/posts', formatted, markdown(formatted).headings)
  assert.equal(search(article, 'trash')[0].excerpt, 'Open Trash and choose Restore.')
  assert.deepEqual(search(entries, 'Как открыть очереди?'), [])
})

function manual() {
  const { pages, groups } = catalog()
  const chapters = new Map(groups.flatMap(group => group.items.map(item => [item.file, item])))
  return [...pages].flatMap(file => {
    const source = read(file)
    return sections(file, source, markdown(source).headings, chapters.get(file))
  })
}

const items = manual()

test('short questions open the relevant guide section in both languages', () => {
  for (const [target, en, ru] of [
    ['datagrid-advanced.md#switch-between-order-statuses', 'order status', 'статусы заказов'],
    ['cli.md#check-the-leading-columns-of-an-index', 'composite index', 'составной индекс'],
    ['ui-components.md#return-focus-after-closing-a-modal-or-drawer', 'modal focus', 'фокус Drawer'],
    ['monitoring-and-observability.md#check-the-queue-worker-and-scheduler', 'queue worker', 'обработчик очереди'],
  ]) {
    for (const query of [en, ru]) assert.equal(search(items, query)[0]?.url, 'docs/' + target, query)
  }
  assert.equal(search(items, 'обработчик формы')[0]?.url, 'docs/forms.md')
})

test('a qualified Go symbol opens the package declaration, including aliased imports', () => {
  for (const [query, target] of [
    ['datagrid.ResolveActions()', 'datagrid.md#resolveactions'],
    ['fields.Text', 'resource-fields.md#text'],
    ['flintmcp.Client', 'integrations-mcp.md#client'],
    ['form.Form', 'form.md#form'],
  ]) assert.equal(search(items, query)[0]?.url, 'reference/go/' + target, query)
})

test('fields and methods show the requested member inside the receiving type', () => {
  for (const [query, target, excerpt] of [
    ['flint.Panel.Run()', 'flint.md#panel', 'Run(options'],
    ['Config.BasePath', 'flint.md#config', 'BasePath string'],
    ['operations.ExportFile.Read', 'operations.md#exportfile', 'Read('],
    ['access.Config.Source', 'access.md#config', 'Source Source'],
    ['datagrid.Page.PageSize', 'datagrid.md#page', 'PageSize int'],
  ]) {
    const hit = search(items, query)[0]
    assert.equal(hit?.url, 'reference/go/' + target, query)
    assert.ok(hit.excerpt.includes(excerpt), hit.excerpt)
  }
})

test('the client name selects the SDK and distinguishes subpath exports', () => {
  for (const client of ['react', 'vue']) {
    for (const [query, fragment] of [
      [' Button', 'button'], ['.Field', 'field'], [' Form', 'formform'],
      [' controllers.createWriteState', 'controllerscreatewritestate'],
      [' datagrid.DataGrid', 'datagriddatagrid'], [' form.FormField', 'formformfield'],
    ]) {
      const hit = search(items, client + query)[0]
      assert.equal(hit?.url, 'reference/sdk/' + client + '.md#' + fragment, client + query)
    }
  }
})

test('each Artisan command opens its definition before setup examples', () => {
  for (const command of commandNames()) {
    const hit = search(items, command)[0]
    assert.ok(hit.url.startsWith('docs/cli.md#'), command)
    assert.ok(hit.excerpt.includes(command), command)
  }
})

test('short searches distinguish installation, post handlers and host policies', () => {
  for (const [query, file] of [
    ['How do I add an admin panel?', 'docs/host-application.md'],
    ['Как поставить админку в свой проект?', 'docs/installation.md'],
    ['Как подключить Vue вместо React?', 'docs/installation.md'],
    ['Мои посты', 'docs/forms.md#my-posts-with-laravel-handlers'],
    ['My posts', 'docs/forms.md#my-posts-with-laravel-handlers'],
    ['Publish a draft', 'docs/posts-tutorial.md#publish-a-draft'],
    ['Формы без CRUD', 'docs/forms.md'],
    ['Пост с файлом', 'examples/starter/VIDEO.md'],
    ['Host owns validation', 'docs/authorization.md#requests-and-validation'],
    ['my login page', 'docs/host-application.md'],
    ['Выгрузить в Excel', 'docs/actions-and-data.md#export-from-a-host-owned-list-without-crud'],
    ['Dynamic forms', 'docs/reactive-and-precognition.md'],
    ['Как настроить права доступа?', 'docs/access.md'],
    ['BasePath', 'docs/configuration.md'],
    ['CLI', 'docs/cli.md'],
    ['flint.Prefix()', 'reference/go/flint.md#prefix'],
  ]) assert.equal(search(items, query)[0]?.url, file, query)
  for (const [query, file] of [
    ['Как построить таблицу?', 'docs/grids.md'],
    ['Удалённый MCP', 'docs/mcp.md'],
    ['Как поменять язык?', 'docs/datagrid-advanced.md'],
  ]) assert.ok(search(items, query).slice(0, 3).some(hit => hit.url.split('#')[0] === file), query)
  const install = 'docs/installation.md#add-flint-to-your-laravel-go-app'
  assert.ok(search(items, 'Laravel Go').slice(0, 5).some(item => item.url === install))
})

test('Russian documentation search prioritizes native Russian guides', () => {
  const ru = ruCatalog()
  const ruChapters = new Map(ru.groups.flatMap(group => group.items.map(item => [item.file, item])))
  const ruItems = [
    ...[...ru.pages].flatMap(file => {
      const source = read(file)
      const url = '/ru/docs/' + file.slice('docs/ru/'.length).replace(/(?:index)?\.md$/, '')
      return sections(url, source, markdown(source).headings, ruChapters.get(file))
    }),
    ...items.map(item => ({ ...item, url: '/' + item.url })),
  ]
  assert.equal(search(ruItems, 'динамические права на поля')[0]?.url, '/ru/docs/organization-fields')
  assert.equal(search(ruItems, 'установка и быстрый старт')[0]?.url, '/ru/docs/installation')
  assert.equal(search(ruItems, 'автономный DataGrid')[0]?.url, '/ru/docs/grids')
})

// This measures chapter discovery on the site. Only the separate live MCP
// check can tell whether Context7 returned the right excerpt and version.
test('readers can find the intended chapter within the first five local results', () => {
  const questions = JSON.parse(read('testdata/docs/context7.json'))
  for (const language of ['en', 'ru']) {
    const missed = []
    for (const question of questions) {
      const hits = search(items, question[language]).slice(0, 5)
      if (!hits.some(hit => question.from.includes(hit.url.split('#')[0]))) missed.push(question.id)
    }
    console.log(language, questions.length - missed.length, 'of', questions.length, 'local top-five hits. Misses:', missed)
    assert(missed.length <= questions.length * 0.05, language + ' chapter recall below 95%')
  }
})
