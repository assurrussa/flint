import { checkPublicCopy, checkPublicFiles } from './public-docs.mjs'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync } from 'node:fs'
import { basename, extname, join } from 'node:path/posix'
import { catalog, contents, markdown, read, root, ruCatalog, ruContents, target } from './content.mjs'

const parsed = new Map()
function page(file) {
  if (!parsed.has(file)) parsed.set(file, markdown(read(file)))
  return parsed.get(file)
}

const lines = new Map()
export function checkLink(from, href) {
  const to = target(from, href)
  if (!to?.fragment) return
  const { file, fragment } = to
  if (file.endsWith('.md')) {
    if (!page(file).headings.some(heading => heading.id === fragment)) throw new Error('Unknown heading')
    return
  }
  const range = /^L(\d+)(?:-L(\d+))?$/.exec(fragment)
  if (range && !to.directory) {
    if (!lines.has(file)) lines.set(file, read(file).trimEnd().split('\n').length)
    const start = Number(range[1])
    const end = Number(range[2] ?? range[1])
    if (start >= 1 && start <= end && end <= lines.get(file)) return
  }
  throw new Error('Invalid source location')
}

// A fragment includes its signature and ends at the next unindented closing
// brace. Whole files can be used even when the example isn't written in Go.
export function source(marker) {
  const [file, ...declarations] = marker.split(' | ')
  target('README.md', file)
  const text = read(file).trimEnd()
  const indent = code => code.replace(/^\t+/gm, tabs => '    '.repeat(tabs.length))
  if (!declarations.length) return file.endsWith('.go') ? indent(text) : text
  const all = text.split('\n')
  return indent(declarations.map(name => {
    if (name === 'package main' && text.includes('package main\n')) return text.slice(text.indexOf('package main\n'))
    const start = all.findIndex(line => [' ', '(', '['].some(next => line.startsWith(name + next)))
    const end = all.indexOf('}', start)
    if (start < 0 || end < 0 || !file.endsWith('.go')) throw new Error('Cannot find ' + name + ' in ' + file)
    return all.slice(start, end + 1).join('\n')
  }).join('\n\n'))
}

// Parse examples without executing their contents. gofmt accepts individual
// statements and declarations on stdin. Some guides show just a struct field.
export function syntax({ language, code, start }) {
  if (language === 'json') {
    JSON.parse(code)
    return
  }
  if (!['sh', 'go'].includes(language)) return
  let input = code
  if (language === 'go') {
    if (/^[A-Z]\w*: /.test(code)) input = 'Example{\n' + code + '\n}'
    if (/^[A-Z]\w+ \[\]\w+ `model:/.test(code)) input = 'type Example struct {\n' + code + '\n}'
  }
  const check = language === 'go' ? spawnSync('gofmt', [], { input }) : spawnSync('sh', ['-n'], { input })
  if (check.error) throw check.error
  if (check.status !== 0) throw new Error(language + ' block at line ' + (start + 1) + ' ' + check.stderr)
}

export function examples(text) {
  const rows = text.split('\n')
  const markers = new Set()
  rows.forEach((row, index) => { if (/^<!--\s*source:/.test(row)) markers.add(index) })
  let synced = 0
  const { blocks } = markdown(text)
  for (const { start, end, language, code } of blocks) {
    if (!language || !/^\s*(?:`{3,}|~{3,})\s*$/.test(rows[end - 1])) throw new Error('Label and close the code fence at line ' + (start + 1))
    for (let line = start; line < end; line++) markers.delete(line)
    if (!markers.delete(start - 1)) continue
    const marker = /^<!-- source: (.+) -->$/.exec(rows[start - 1])?.[1]
    if (!marker || !marker.split(' | ')[0].endsWith('.' + language) || code !== source(marker)) {
      throw new Error('Example differs from ' + rows[start - 1] + ' at line ' + (start + 1))
    }
    synced++
  }
  if (markers.size) throw new Error('Expected a code block after ' + rows[[...markers][0]])
  return synced
}

function inventory(files) {
  const names = new Map()
  for (const file of files) {
    if (!/^reference\/(go|sdk)\//.test(file)) continue
    const pkg = file.endsWith('/datagrid-laravel.md') ? 'gridlaravel' : basename(file, '.md').split('-').at(-1)
    names.set(pkg, new Set(page(file).headings.filter(h => h.level === 3).map(h => h.text)))
  }
  return names
}

export function references(blocks, names) {
  const used = new Set()
  function lookup(pkg, name) {
    if (!names.get(pkg)?.has(name)) throw new Error('Unknown public identifier ' + pkg + '.' + name)
    used.add(pkg + '.' + name)
  }
  for (const { language, code } of blocks) {
    if (language === 'go') {
      for (const [, pkg, name] of code.matchAll(/(?<![\w.])(\w+)\.([A-Z]\w*)/g)) {
        if (names.has(pkg) && !['react', 'vue'].includes(pkg)) lookup(pkg, name)
      }
    }
    if (!['tsx', 'ts', 'js', 'vue'].includes(language)) continue
    const imports = /import\s+(?:type\s+)?\{([^}]+)\}\s+from\s+['"]@assurrussa\/flint-(react|vue)(?:-components)?(?:\/([\w-]+))?['"]/g
    for (const [, specifiers, client, subpath] of code.matchAll(imports)) {
      for (const specifier of specifiers.split(',')) {
        const key = specifier.trim().replace(/^type\s+/, '').split(/\s+as\s+/)[0]
        const prefix = subpath && subpath !== 'ui' ? subpath + '.' : ''
        if (key) lookup(client, prefix + key)
      }
    }
  }
  return used
}

export function contextFiles(config, files, sourceRoot = root) {
  // This project uses explicit repository paths and filename exclusions.
  const indexed = file => config.folders.some(dir => file.startsWith(dir + '/')) &&
    !config.excludeFolders.some(dir => file.startsWith(dir + '/')) && !config.excludeFiles.includes(basename(file))
  for (const file of files) {
    if (!indexed(file)) throw new Error('Missing from Context7: ' + file)
  }
  function visit(folder) {
    for (const entry of readdirSync(join(sourceRoot, folder), { withFileTypes: true })) {
      const file = join(folder, entry.name)
      if (config.excludeFolders.includes(file)) continue
      if (entry.isDirectory() && (entry.name === 'node_modules' || entry.name === '.cache' || entry.name === 'test-results')) continue
      if (entry.isDirectory()) visit(file)
      if (['.md', '.mdx', '.markdown', '.txt', '.html', '.rst', '.asciidoc', '.adoc', '.ipynb'].includes(extname(file)) && indexed(file) && !files.has(file)) {
        throw new Error('Add to the contents or exclude from Context7: ' + file)
      }
    }
  }
  for (const dir of config.folders) {
    target('README.md', dir, sourceRoot)
    visit(dir)
  }
}

export function commandNames() {
  const names = new Set()
  for (const dir of ['internal', 'integrations']) {
    for (const path of readdirSync(join(root, dir), { recursive: true })) {
      if (!path.endsWith('.go') || path.endsWith('_test.go') || path.includes('/testdata/')) continue
      const text = read(join(dir, path))
      for (const [, key] of text.matchAll(/^func \([^)]+\) Name\(\) string\s*\{\s*return ("flint:[\w:-]+"|\w+)\s*}/gm)) {
        const value = key.startsWith('"') ? key : text.match(new RegExp('\\b' + key + '\\s*=\\s*("flint:[\\w:-]+")'))?.[1]
        if (value) names.add(JSON.parse(value))
      }
    }
  }
  return names
}

function check() {
  const { pages, groups } = catalog()
  const ru = ruCatalog()
  for (const { items } of groups) {
    for (const { file, summary } of items) {
      if (!summary || summary.length > 155) throw new Error('Add a short description for ' + file + ' in ' + contents)
    }
  }
  for (const { items } of ru.groups) {
    for (const { file, summary } of items) {
      if (!summary || summary.length > 155) throw new Error('Add a short description for ' + file + ' in ' + ruContents)
    }
  }
  const context = JSON.parse(read('context7.json'))
  contextFiles(context, pages)
  const inputs = new Set(['README.md', 'CONTRIBUTING.md', 'CHANGELOG.md', 'context7.json', 'testdata/docs/context7.json', ...pages, ...ru.pages])
  for (const file of inputs) checkPublicCopy(file, file + '\n' + read(file))
  const folders = [...context.folders.filter(dir => !dir.startsWith('examples/')), 'examples', 'testdata/docs', 'testdata/first-login']
  checkPublicFiles(root, folders, /\.(?:mdx?|markdown|txt|html|rst|asciidoc|adoc|ipynb|svg|go|tsx?|jsx?|vue|css|mjs)$/i)
  const cli = new Set(read('docs/cli.md').match(/\bflint:[\w:-]+/g))
  const commands = commandNames()
  for (const command of commands.symmetricDifference(cli)) throw new Error('CLI reference differs for ' + command)

  const maintainerDocs = readdirSync(join(root, 'maintainers'))
    .filter(entry => entry.endsWith('.md'))
    .map(entry => 'maintainers/' + entry)
  const documents = [...pages, ...ru.pages, 'README.md', 'CONTRIBUTING.md', ...maintainerDocs]
  for (const entry of readdirSync(join(root, 'docs'))) {
    if (!entry.endsWith('.md') || pages.has('docs/' + entry)) continue
    throw new Error(entry + ' has no entry in ' + contents + '; move internal notes to maintainers/')
  }
  if (existsSync(join(root, 'docs/ru'))) {
    for (const entry of readdirSync(join(root, 'docs/ru'))) {
      if (!entry.endsWith('.md') || ru.pages.has('docs/ru/' + entry)) continue
      throw new Error('docs/ru/' + entry + ' has no entry in ' + ruContents)
    }
  }
  for (const file of maintainerDocs) {
    if (!page('CONTRIBUTING.md').links.some(link => link.href.split('#')[0] === file)) {
      throw new Error(file + ' has no entry in CONTRIBUTING.md')
    }
  }
  const names = inventory(pages)
  const used = new Set()
  let synced = 0
  let links = 0
  let blocks = 0
  for (const file of documents) {
    const doc = page(file)
    try {
      if (doc.headings.filter(h => h.level === 1).length !== 1) throw new Error('Use a single page title')
      for (const link of doc.links) {
        try {
          checkLink(file, link.href)
          if (link.image && !link.text.trim()) throw new Error('Missing alternative text')
          links++
        } catch (error) {
          throw new Error('line ' + link.line + ' ' + link.href + ' ' + error.message)
        }
      }
      if (doc.blocks.length) synced += examples(read(file))
      doc.blocks.forEach(syntax)
      blocks += doc.blocks.length
      for (const name of references(doc.blocks, names)) used.add(name)
    } catch (error) {
      throw new Error(file + ' ' + error.message)
    }
  }
  console.log(documents.length, 'documents (' + ru.pages.size + ' RU),', links, 'link targets,', blocks, 'blocks,',
    synced, 'source examples,', used.size, 'public names and', commands.size, 'commands checked')
}

if (import.meta.main) check()
