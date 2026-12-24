// Stage only the public reading list. Repository-only links open the source
// revision. Markdown downloads and the search index use these same pages.
import { cpSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { sections } from './search.mjs'
import { catalog, contents, markdown, read, root, ruCatalog, ruContents, target } from './content.mjs'

const { pages, groups, go } = catalog()
const ru = ruCatalog()
const allPages = new Set([...pages, ...ru.pages])
const { base, ref, channel, versions } = JSON.parse(process.env.FLINT_MANUAL)
const repository = 'https://github.com/assurrussa/flint'
const origin = 'https://assurrussa.github.io'
const here = origin + base
const work = '.work/source'
const assets = work + '/public'
const installation = read('docs/installation.md').match(/^go get github\.com\/assurrussa\/flint@(\S+)$/m)[1]
const shortVersion = installation.split('-').at(-1)
const module = read('go.mod')
const goVersion = module.match(/^go (\S+)$/m)[1]
const laravelVersion = module.match(/^\s*go\.laravel\.com v(\S+)$/m)[1]
const prerelease = installation.includes('-')
const sourceURL = (file, dir = false) => repository + (dir ? '/tree/' : '/blob/') + ref + '/' + file
const route = file => {
  if (file.startsWith('docs/ru/')) {
    return '/ru/docs/' + file.slice('docs/ru/'.length).replace(/(?:index)?\.md$/, '')
  }
  return '/' + file.replace(/README\.md$/, 'index.md').replace(/VIDEO\.md$/, 'video.md')
    .replace(/(?:index)?\.md$/, '')
}
const copy = (file, to) => {
  mkdirSync(dirname(to), { recursive: true })
  cpSync(join(root, file), to)
}
function save(file, value) {
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, value.trimEnd() + '\n')
}

const images = new Set(['docs/starter-dashboard-react.png', 'docs/host-dashboard-react.png', 'docs/starter-host-posts-vue.png'])

function rewrite(file, href, raw) {
  const link = target(file, href)
  if (!link) return href
  const hash = link.fragment ? '#' + link.fragment : ''
  if (href.startsWith('#') && !raw) return href
  if (allPages.has(link.file)) return (raw ? here.slice(0, -1) : '') + route(link.file) + hash
  if (/\.(png|webp|jpe?g|gif|svg)$/i.test(link.file)) {
    images.add(link.file)
    return (raw ? here : '/') + link.file + hash
  }
  return sourceURL(link.file, link.directory) + hash
}

// Keep fences verbatim. No site syntax belongs in repository examples.
function transform(file, text, doc, raw) {
  const links = new Map(doc.links.map(({ href }) => [href, rewrite(file, href, raw)]))
  const lines = text.split('\n')
  const output = []
  let i = 0
  function ordinary(end) {
    for (; i < end; i++) {
      output.push(lines[i].replace(/\]\(([^\s)]+)\)/g, (match, href) => links.has(href) ? '](' + links.get(href) + ')' : match))
    }
  }
  for (let j = 0; j < doc.blocks.length; j++) {
    const block = doc.blocks[j]
    ordinary(block.start)
    const next = doc.blocks[j + 1]
    if (!raw && block.language === 'tsx' && next?.language === 'vue' && !lines.slice(block.end, next.start).join('').trim()) {
      output.push('::: code-group', '', '```tsx [React]', block.code, '```', '', '```vue [Vue]', next.code, '```', '', ':::')
      i = next.end
      j++
    } else {
      output.push(...lines.slice(i, block.end))
      i = block.end
    }
  }
  ordinary(lines.length)
  const body = output.join('\n')
  if (raw) return body
  return body.replace(/<!-- demo: drafts -->\n!\[[^\n]+\]\([^)]+\)/, '<ClientPreview />')
    .replace(/<!-- demo: components -->\n!\[[^\n]+\]\([^)]+\)/, '<ClientPreview gallery />')
    .replace(/<!-- demo: context7 -->(?:\n!\[[^\n]+\]\([^)]+\))?/, '<Context7Questions />')
}

const intro = 'Flint adds an Inertia admin panel to Laravel Go. Use existing request handlers, policies, models and authentication with embedded React or Vue clients.'
const ruIntro = 'Flint добавляет модульную Inertia-админку в приложение Laravel Go. Сохраните свои хендлеры, политики, модели и аутентификацию с клиентами React или Vue.'
const index = ['# Flint for Laravel Go', '', '> ' + intro, '',
  'This edition covers `github.com/assurrussa/flint@' + installation + '`. Start with installation and choose the sign-in flow for the host.']
const full = ['# Flint for Laravel Go', '', '> ' + intro, '', 'Installation revision `' + installation + '`.']
const chapters = new Map()
const rawLink = file => here + 'markdown/' + file
for (const group of [{ title: 'Overview', items: [{ title: 'Documentation', file: contents }] }, ...groups,
  { title: 'Go package reference', items: go }]) {
  index.push('', '## ' + group.title, '')
  for (const { title, file, summary } of group.items) {
    chapters.set(file, { title, summary })
    index.push('- [' + title + '](' + rawLink(file) + ')' + (summary ? ': ' + summary : ''))
  }
}
index.push('', '## Optional', '', '- [Complete Markdown manual](' + here + 'llms-full.txt)', '- [Repository](' + repository + ')')

const ruChapters = new Map([[ruContents, { title: 'Документация', summary: '' }]])
for (const group of ru.groups) {
  for (const { title, file, summary } of group.items) {
    ruChapters.set(file, { title, summary })
  }
}

const routes = []
const search = []
for (const file of pages) {
  const text = read(file)
  const doc = markdown(text)
  const raw = transform(file, text, doc, true)
  const url = route(file)
  const chapter = chapters.get(file)
  search.push(...sections(url, text, doc.headings, chapter))
  const front = {
    source: sourceURL(file), raw: '/markdown/' + file,
    description: chapter?.summary || doc.headings[0].text + ' · Flint for Laravel Go. ' + intro,
    outline: file.startsWith('reference/') ? 2 : [2, 3],
    editLink: false,
  }
  if (text.includes('<!-- demo: context7 -->')) {
    // Publish only the reader-facing fields, never the grading rules.
    front.questions = JSON.parse(read('testdata/docs/context7.json')).map(item => {
      const guide = item.from[0]
      const { exampleLanguage = 'Go', lookupLanguage = exampleLanguage } = item
      return {
        id: item.id, title: item.title, query: item.lookup ?? item.en, language: lookupLanguage,
        en: item.en, ru: item.ru,
        guide: chapters.get(guide)?.title || guide, url: route(guide) + (item.section ? '#' + item.section : ''),
      }
    })
  }
  save(work + url + (url.endsWith('/') ? 'index' : '') + '.md', '---\n' + JSON.stringify(front) + '\n---\n\n' + transform(file, text, doc, false))
  save(assets + '/markdown/' + file, raw)
  full.push('', '---', '', 'Source ' + rawLink(file), '', raw)
  routes.push({ file, url, title: doc.headings[0].text, headings: doc.headings.map(h => h.id) })
}

const ruRoutes = []
const ruSearch = []
for (const file of ru.pages) {
  const text = read(file)
  const doc = markdown(text)
  const raw = transform(file, text, doc, true)
  const url = route(file)
  const chapter = ruChapters.get(file)
  ruSearch.push(...sections(url, text, doc.headings, chapter))
  const front = {
    source: sourceURL(file), raw: '/markdown/' + file,
    description: chapter?.summary || doc.headings[0].text + ' · Flint для Laravel Go. ' + ruIntro,
    outline: [2, 3],
    editLink: false,
  }
  if (text.includes('<!-- demo: context7 -->')) {
    front.questions = JSON.parse(read('testdata/docs/context7.json')).map(item => {
      const guide = item.from[0]
      const ruGuide = guide.startsWith('docs/') ? 'docs/ru/' + guide.slice('docs/'.length) : null
      const useRu = ruGuide && ru.pages.has(ruGuide)
      const { exampleLanguage = 'Go', lookupLanguage = exampleLanguage } = item
      return {
        id: item.id, title: item.title, query: item.lookup ?? item.en, language: lookupLanguage,
        en: item.en, ru: item.ru,
        guide: (useRu ? ruChapters.get(ruGuide)?.title : chapters.get(guide)?.title) || guide,
        url: useRu ? route(ruGuide) : (route(guide) + (item.section ? '#' + item.section : '')),
      }
    })
  }
  save(work + url + (url.endsWith('/') ? 'index' : '') + '.md', '---\n' + JSON.stringify(front) + '\n---\n\n' + transform(file, text, doc, false))
  save(assets + '/markdown/' + file, raw)
  ruRoutes.push({ file, url, title: doc.headings[0].text, headings: doc.headings.map(h => h.id) })
}

const legacyRedirects = {
  accessibility: 'docs/ui-components',
  'admin-invitations': 'docs/admin-invitations-and-profiles',
  backoffice: 'docs/recipes',
  'batch-edit': 'docs/actions-and-data',
  'catalog-package': 'docs/modules-and-slots',
  'command-editor': 'docs/actions-and-data',
  'component-gallery': 'docs/ui-components',
  components: 'docs/ui-components',
  dashboard: 'docs/ui-components',
  datagrid: 'docs/datagrid-advanced',
  'datagrid-resource-map': 'docs/resources',
  'developer-mcp': 'docs/mcp',
  extensions: 'docs/modules-and-slots',
  gallery: 'docs/files-and-richtext',
  'header-links': 'docs/modules-and-slots',
  'laravel-services': 'docs/background-operations',
  modules: 'docs/modules-and-slots',
  'native-scopes': 'docs/fields-and-files',
  'navigation-dashboard': 'docs/navigation',
  'notification-center': 'docs/background-operations',
  'notification-preferences': 'docs/background-operations',
  observability: 'docs/monitoring-and-observability',
  otp: 'docs/admin-invitations-and-profiles',
  precognition: 'docs/reactive-and-precognition',
  'queue-monitor': 'docs/monitoring-and-observability',
  'reactive-forms': 'docs/reactive-and-precognition',
  'relation-forms': 'docs/relations',
  'relation-manager': 'docs/relations',
  'remote-mcp': 'docs/mcp',
  requests: 'docs/authorization',
  'resource-actions': 'docs/actions-and-data',
  'resource-export': 'docs/actions-and-data',
  'resource-fields': 'docs/fields-and-files',
  'resource-files': 'docs/files-and-richtext',
  'resource-history': 'docs/actions-and-data',
  'resource-import': 'docs/actions-and-data',
  'resource-links': 'docs/fields-and-files',
  'resource-modules': 'docs/resources',
  'rich-text': 'docs/files-and-richtext',
  'staff-profiles': 'docs/admin-invitations-and-profiles',
  'standalone-forms': 'docs/forms',
  translations: 'docs/fields-and-files',
  'tree-picker': 'docs/relations',
  'workflow-monitor': 'docs/monitoring-and-observability',
  workspace: 'docs/datagrid-advanced',
}
for (const [oldSlug, targetPath] of Object.entries(legacyRedirects)) {
  if (pages.has('docs/' + oldSlug + '.md')) continue
  const dest = base + targetPath
  const html = [
    '<!doctype html><html lang="en"><head><meta charset="utf-8">',
    '<title>Redirecting…</title>',
    '<link rel="canonical" href="' + origin + dest + '">',
    '<meta http-equiv="refresh" content="0; url=' + dest + '">',
    '<script>location.replace(' + JSON.stringify(dest) + ' + (location.hash || ""))</script>',
    '</head><body><p>Redirecting to <a href="' + dest + '">' + dest + '</a>…</p></body></html>',
  ].join('')
  save(assets + '/docs/' + oldSlug + '.html', html)
  save(assets + '/docs/' + oldSlug + '/index.html', html)
}

for (const image of images) copy(image, join(assets, image))
for (const name of ['manrope', 'inter', 'fira-code']) {
  copy('ui/src/shared/fonts/' + name + '-OFL.txt', assets + '/fonts/' + name + '-OFL.txt')
}
cpSync('mark.svg', assets + '/mark.svg')
save(assets + '/search.json', JSON.stringify(search))
if (ruRoutes.length) {
  save(assets + '/search-ru.json', JSON.stringify([...ruSearch, ...search]))
}
save(assets + '/llms.txt', index.join('\n'))
save(assets + '/llms-full.txt', full.join('\n'))
save(work + '/index.md', '---\nlayout: page\ntitle: Flint for Laravel Go\ntitleTemplate: false\ndescription: ' + intro + '\n---\n\n<FlintHome />')
const localeHomes = []
if (ruRoutes.length) {
  save(work + '/ru/index.md', '---\nlayout: page\ntitle: Flint для Laravel Go\ntitleTemplate: false\ndescription: ' + ruIntro + '\n---\n\n<FlintHome />')
  localeHomes.push('/ru/')
}
const sidebar = [
  { text: 'Documentation', link: route(contents) },
  ...groups.map(({ title, items }) => ({
    text: title, collapsed: !['Getting started', 'Fundamentals'].includes(title),
    items: items.map(item => ({ text: item.title, link: route(item.file) })),
  })),
  { text: 'Go packages', collapsed: true, items: go.map(item => ({ text: item.title, link: route(item.file) })) },
]
const ruSidebar = ruRoutes.length ? [
  { text: 'Обзор', link: route(ruContents) },
  ...ru.groups.map(({ title, items }) => ({
    text: title, collapsed: false,
    items: items.map(item => ({ text: item.title, link: route(item.file) })),
  })),
  {
    text: 'Справочник API (EN)', collapsed: true,
    items: [
      { text: 'Go packages', link: '/reference/packages' },
      { text: 'React SDK exports', link: '/reference/sdk/react' },
      { text: 'Vue SDK exports', link: '/reference/sdk/vue' },
    ],
  },
] : []
const manifest = {
  channel, versions, here, base, ref, installation, shortVersion, goVersion, laravelVersion, prerelease,
  intro, ruIntro, sidebar, ruSidebar, routes, ruRoutes, localeHomes,
  enPaths: routes.map(r => r.url),
  ruPaths: ruRoutes.map(r => r.url),
}
save('.work/manifest.json', JSON.stringify(manifest))
save(assets + '/manual.json', JSON.stringify({
  channel, ref, installation,
  pages: routes.map(({ url }) => url),
  ruPages: ruRoutes.map(({ url }) => url),
}))
console.log('Staged', channel, routes.length, 'EN +', ruRoutes.length, 'RU documents and', images.size, 'images.')
