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
  const structs = new Map()
  const methods = new Map()
  for (const file of files) {
    if (!/^reference\/(go|sdk)\//.test(file)) continue
    const pkg = file.endsWith('/datagrid-laravel.md') ? 'gridlaravel' : basename(file, '.md').split('-').at(-1)
    const text = read(file)
    const pkgNames = names.get(pkg) ?? new Set()
    for (const h of page(file).headings.filter(h => h.level === 3)) pkgNames.add(h.text)
    names.set(pkg, pkgNames)
    if (!file.startsWith('reference/go/')) continue
    for (const section of text.split(/(?=^### )/m)) {
      const heading = /^### (\w+)\n/.exec(section)?.[1]
      if (!heading) continue
      const key = pkg + '.' + heading
      const fieldTable = /\| Field \| Type and behavior \|\n\| --- \| --- \|\n([\s\S]*?)(?:\n\n|$)/.exec(section)?.[1]
      if (fieldTable) {
        const fields = structs.get(key) ?? new Set()
        for (const m of fieldTable.matchAll(/^\| \[`(\w+)`\]/gm)) fields.add(m[1])
        if (fields.size) structs.set(key, fields)
      }
      const methodTable = /\| Method \| Signature and behavior \|\n\| --- \| --- \|\n([\s\S]*?)(?:\n\n|$)/.exec(section)?.[1]
      if (methodTable) {
        const decls = methods.get(key) ?? new Set()
        for (const m of methodTable.matchAll(/^\| \[`(\w+)`\]/gm)) decls.add(m[1])
        if (decls.size) methods.set(key, decls)
      }
    }
  }
  return { names, structs, methods }
}

function stripGoStringsAndComments(code) {
  return code.replace(/\/\/[^\n]*|\/\*[\s\S]*?\*\/|`[^`]*`|"(?:\\.|[^"\\])*"/g, match =>
    match.startsWith('//') || match.startsWith('/*') ? '' : '""',
  )
}

function topLevelCallArgs(clean, openParenIndex) {
  let depth = 1
  let pos = openParenIndex + 1
  let cur = ''
  const args = []
  while (pos < clean.length && depth > 0) {
    const ch = clean[pos++]
    if (ch === '{' || ch === '(' || ch === '[') {
      depth++
      cur += ch
    } else if (ch === '}' || ch === ')' || ch === ']') {
      depth--
      if (depth === 0) {
        if (cur.trim()) args.push(cur.trim())
      } else {
        cur += ch
      }
    } else if (ch === ',' && depth === 1) {
      if (cur.trim()) args.push(cur.trim())
      cur = ''
    } else {
      cur += ch
    }
  }
  return depth === 0 ? args : null
}

export function checkGoContracts(blocks, structs, panelMethods) {
  for (const { language, code, start } of blocks) {
    if (language !== 'go') continue
    const clean = stripGoStringsAndComments(code)
    for (const match of clean.matchAll(/(?<![\w.])flint\.Model\b/g)) {
      let pos = match.index + match[0].length
      while (pos < clean.length && /\s/.test(clean[pos])) pos++
      if (clean[pos] === '[') {
        let bracketDepth = 1
        pos++
        while (pos < clean.length && bracketDepth > 0) {
          if (clean[pos] === '[') bracketDepth++
          else if (clean[pos] === ']') bracketDepth--
          pos++
        }
        while (pos < clean.length && /\s/.test(clean[pos])) pos++
      }
      if (clean[pos] !== '(') continue
      const args = topLevelCallArgs(clean, pos)
      if (args && args.length > 1) {
        throw new Error('flint.Model() accepts a single flint.Resource[T] argument at line ' + (start + 1))
      }
    }
    for (const match of clean.matchAll(/(?<![\w.])flint\.New\s*\(/g)) {
      const args = topLevelCallArgs(clean, match.index + match[0].length - 1)
      if (args && args.length > 2 && args.some(arg => /\.\.\.$/.test(arg))) {
        throw new Error('flint.New() cannot combine extra modules with a ... spread argument at line ' + (start + 1))
      }
    }
    if (/\breturn\s+laravel\.Run\s*\(/.test(clean)) {
      throw new Error('laravel.Run() does not return a value at line ' + (start + 1))
    }
    if (panelMethods?.size) {
      for (const [, method] of clean.matchAll(/\bpanel\.([A-Z]\w*)\s*\(/g)) {
        if (!panelMethods.has(method)) {
          throw new Error('Unknown *flint.Panel method panel.' + method + ' at line ' + (start + 1))
        }
      }
    }
    if (!structs?.size) continue
    const lit = /(?<![\w.])(\w+)\.([A-Z]\w*)(?:\[[^\]\n]+\])?\s*\{/g
    for (const match of clean.matchAll(lit)) {
      const key = match[1] + '.' + match[2]
      const allowed = structs.get(key)
      if (!allowed) continue
      let depth = 1
      let pos = match.index + match[0].length
      let token = ''
      let atFieldStart = true
      while (pos < clean.length && depth > 0) {
        const ch = clean[pos++]
        if (ch === '{' || ch === '(' || ch === '[') {
          depth++
          atFieldStart = false
          token = ''
        } else if (ch === '}' || ch === ')' || ch === ']') {
          depth--
          if (depth === 1) { atFieldStart = false; token = '' }
        } else if (depth === 1) {
          if (ch === ',') {
            atFieldStart = true
            token = ''
          } else if (ch === ':') {
            const name = token.trim()
            if (atFieldStart && /^[A-Z]\w*$/.test(name) && !allowed.has(name)) {
              throw new Error('Unknown struct field ' + key + '.' + name + ' at line ' + (start + 1))
            }
            atFieldStart = false
            token = ''
          } else if (atFieldStart) {
            if (/\s/.test(ch)) {
              if (token.trim()) token += ch
            } else if (/\w/.test(ch)) {
              token += ch
            } else {
              atFieldStart = false
              token = ''
            }
          }
        }
      }
    }
  }
}

export function flintBuildOptionKeys() {
  const text = read('ui/tools/build.d.mts')
  const block = /export interface FlintBuildOptions\s*\{([\s\S]*?)\n\}/.exec(text)?.[1] ?? ''
  return new Set([...block.matchAll(/^\s*(\w+)\??:/gm)].map(m => m[1]))
}

export function checkFlintBuildCalls(blocks, allowedOptions = flintBuildOptionKeys()) {
  for (const { language, code, start } of blocks) {
    if (!['ts', 'tsx', 'js', 'mjs'].includes(language)) continue
    const clean = stripGoStringsAndComments(code)
    for (const match of clean.matchAll(/\bflintBuild\s*\(\s*([^\s,)]+)/g)) {
      const arg = match[1]
      if (arg.startsWith('{') || arg.startsWith('[')) {
        throw new Error('flintBuild() first argument must be "react" or "vue" at line ' + (start + 1))
      }
      if (/^['"]/.test(arg) && !/^['"](?:react|vue)['"]$/.test(arg)) {
        // Check raw code at same position since single-quoted strings aren't stripped, double-quoted become ""
        const rawSlice = code.slice(match.index, match.index + 64)
        const rawArg = /\bflintBuild\s*\(\s*([^\s,)]+)/.exec(rawSlice)?.[1] ?? arg
        if (!/^['"](?:react|vue)['"]$/.test(rawArg)) {
          throw new Error('flintBuild() client must be "react" or "vue" at line ' + (start + 1))
        }
      }
      if (!allowedOptions?.size) continue
      // Check top-level object literal keys in second argument if present.
      const afterArg = clean.slice(match.index + match[0].length)
      const commaObj = /^\s*,\s*\{/.exec(afterArg)
      if (!commaObj) continue
      let pos = commaObj[0].length
      let depth = 1
      let token = ''
      let atKeyStart = true
      while (pos < afterArg.length && depth > 0) {
        const ch = afterArg[pos++]
        if (ch === '{' || ch === '(' || ch === '[') {
          depth++
          atKeyStart = false
          token = ''
        } else if (ch === '}' || ch === ')' || ch === ']') {
          depth--
          if (depth === 1) { atKeyStart = false; token = '' }
        } else if (depth === 1) {
          if (ch === ',') {
            atKeyStart = true
            token = ''
          } else if (ch === ':') {
            const name = token.trim()
            if (atKeyStart && /^[a-zA-Z_]\w*$/.test(name) && !allowedOptions.has(name)) {
              throw new Error('Unknown flintBuild option "' + name + '" at line ' + (start + 1))
            }
            atKeyStart = false
            token = ''
          } else if (atKeyStart) {
            if (/\s/.test(ch)) {
              if (token.trim()) token += ch
            } else if (/\w/.test(ch)) {
              token += ch
            } else {
              atKeyStart = false
              token = ''
            }
          }
        }
      }
    }
  }
}

export function checkPublicDocLink(from, href) {
  checkLink(from, href)
  const resolved = target(from, href)
  if (from.startsWith('docs/') && resolved?.file?.startsWith('maintainers/')) {
    throw new Error('Public doc must not link into maintainers/')
  }
}

export function checkPublicClientFS(file, blocks) {
  if (file !== 'README.md' && !file.startsWith('docs/')) return
  for (const { language, code, start } of blocks) {
    if (language !== 'go' || code.includes('flint-doc:omit-client-fs')) continue
    const clean = stripGoStringsAndComments(code)
    for (const m of clean.matchAll(/\bflint\.New\s*\(\s*flint\.Config\s*\{/g)) {
      let depth = 1
      let pos = m.index + m[0].length
      let topLevel = ''
      while (pos < clean.length && depth > 0) {
        const ch = clean[pos++]
        if (ch === '{' || ch === '(' || ch === '[') {
          depth++
        } else if (ch === '}' || ch === ')' || ch === ']') {
          depth--
        } else if (depth === 1) {
          topLevel += ch
        }
      }
      if (depth !== 0 || !/\b(?:ClientFS|Vite)\s*:/.test(topLevel)) {
        throw new Error('flint.New(flint.Config{...}) must set ClientFS or Vite at line ' + (start + 1))
      }
    }
  }
}

export function checkInlinePanelMethods(text, panelMethods) {
  if (!panelMethods?.size) return
  for (const [, method] of text.matchAll(/`panel\.([A-Z]\w*)\b/g)) {
    if (!panelMethods.has(method)) throw new Error('Unknown *flint.Panel method panel.' + method + '()')
  }
}

export function commandSpec() {
  const specs = new Map()
  for (const dir of ['internal', 'integrations']) {
    for (const path of readdirSync(join(root, dir), { recursive: true })) {
      if (!path.endsWith('.go') || path.endsWith('_test.go') || path.includes('/testdata/')) continue
      const text = read(join(dir, path))
      const byReceiver = new Map()
      for (const [, recv, key] of text.matchAll(/^func \((?:\w+\s+)?\*?(\w+)\)\s*Name\(\) string\s*\{\s*return ("flint:[\w:-]+"|\w+)\s*}/gm)) {
        const value = key.startsWith('"') ? key : text.match(new RegExp('\\b' + key + '\\s*=\\s*("flint:[\\w:-]+")'))?.[1]
        if (!value) continue
        const cmd = JSON.parse(value)
        byReceiver.set(recv, cmd)
        if (!specs.has(cmd)) specs.set(cmd, new Set(['help', 'h']))
      }
      for (const [recv, cmd] of byReceiver) {
        const fn = new RegExp('^func \\((?:\\w+\\s+)?\\*?' + recv + '\\)\\s*Flags\\([^)]*\\)\\s*\\{([\\s\\S]*?)^\\}', 'gm')
        for (const [, body] of text.matchAll(fn)) {
          for (const [, flagName] of body.matchAll(/\.(?:BoolVar|StringVar|IntVar|Int64Var|UintVar|Float64Var|DurationVar|Var)\([^,]+,\s*"([\w-]+)"/g)) {
            specs.get(cmd).add(flagName)
          }
          for (const [, flagName] of body.matchAll(/\.(?:Bool|String|Int|Int64|Uint|Float64|Duration|Func)\(\s*"([\w-]+)"/g)) {
            specs.get(cmd).add(flagName)
          }
        }
        const iso = new RegExp('^func \\((?:\\w+\\s+)?\\*?' + recv + '\\)\\s*Isolation\\(', 'm')
        if (iso.test(text)) specs.get(cmd).add('isolated')
      }
    }
  }
  return specs
}

export function commandNames() {
  return new Set(commandSpec().keys())
}

export function extractCLICommands(text) {
  const withoutDomEvents = text.replace(/\b(?:new\s+(?:Custom)?Event|addEventListener|removeEventListener)\s*\(\s*['"][^'"]+['"]/g, '')
  return [...withoutDomEvents.matchAll(/\b(flint:[a-z0-9:*-]+)/g)]
    .map(m => m[1])
    .filter(cmd => !cmd.includes('*') && /[a-z0-9]$/.test(cmd))
}

export function checkCLIUsage(text, blocks, specs) {
  const valid = new Set(specs.keys())
  // Check every concrete flint:<name> mention (skip wildcard prefixes like flint:make:*).
  for (const cmd of extractCLICommands(text)) {
    if (!valid.has(cmd)) throw new Error('Unknown CLI command ' + cmd)
  }
  // Check flags passed to flint:<cmd> in shell blocks (including backslash continuations).
  for (const { language, code, start } of blocks) {
    if (language !== 'sh') continue
    const joined = code.replace(/\\\n[ \t]*/g, ' ')
    for (const line of joined.split('\n')) {
      const m = /\b(flint:[a-z][a-z0-9:-]*[a-z0-9])\b(.*)$/.exec(line)
      if (!m) continue
      const [, cmd, rest] = m
      const allowed = specs.get(cmd)
      if (!allowed) continue
      for (const [, flag] of rest.matchAll(/(?:^|\s)--([a-z][a-z0-9-]*)/g)) {
        if (!allowed.has(flag)) {
          throw new Error('Unknown flag --' + flag + ' for ' + cmd + ' at line ' + (start + 1))
        }
      }
    }
  }
  // Check flags documented on Markdown table rows starting with | `flint:<cmd>...` |.
  for (const [idx, row] of text.split('\n').entries()) {
    const m = /^\|\s*`(flint:[a-z][a-z0-9:-]*[a-z0-9])[^`]*`\s*\|(.*)$/.exec(row)
    if (!m) continue
    const [, cmd, rest] = m
    const allowed = specs.get(cmd)
    if (!allowed) continue
    for (const [, flag] of rest.matchAll(/`--([a-z][a-z0-9-]*)(?:[=`\s|]|$)/g)) {
      if (!allowed.has(flag)) {
        throw new Error('Unknown table flag --' + flag + ' for ' + cmd + ' at line ' + (idx + 1))
      }
    }
  }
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
  const cli = new Set(extractCLICommands(read('docs/cli.md')))
  const specs = commandSpec()
  const commands = new Set(specs.keys())
  for (const command of commands.symmetricDifference(cli)) throw new Error('CLI reference differs for ' + command)
  if (existsSync(join(root, 'docs/ru/cli.md'))) {
    const ruCLI = new Set(extractCLICommands(read('docs/ru/cli.md')))
    for (const command of commands.symmetricDifference(ruCLI)) throw new Error('RU CLI reference differs for ' + command)
  }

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
  const { names, structs, methods } = inventory(pages)
  const panelMethods = methods.get('flint.Panel')
  const used = new Set()
  let synced = 0
  let links = 0
  let blocks = 0
  for (const file of documents) {
    const raw = read(file)
    const doc = page(file)
    try {
      if (doc.headings.filter(h => h.level === 1).length !== 1) throw new Error('Use a single page title')
      for (const link of doc.links) {
        try {
          checkPublicDocLink(file, link.href)
          if (link.image && !link.text.trim()) throw new Error('Missing alternative text')
          links++
        } catch (error) {
          throw new Error('line ' + link.line + ' ' + link.href + ' ' + error.message)
        }
      }
      if (doc.blocks.length) synced += examples(raw)
      doc.blocks.forEach(syntax)
      blocks += doc.blocks.length
      for (const name of references(doc.blocks, names)) used.add(name)
      checkGoContracts(doc.blocks, structs, panelMethods)
      checkPublicClientFS(file, doc.blocks)
      checkFlintBuildCalls(doc.blocks)
      checkInlinePanelMethods(raw, panelMethods)
      if (!file.startsWith('maintainers/')) checkCLIUsage(raw, doc.blocks, specs)
    } catch (error) {
      throw new Error(file + ' ' + error.message)
    }
  }
  console.log(documents.length, 'documents (' + ru.pages.size + ' RU),', links, 'link targets,', blocks, 'blocks,',
    synced, 'source examples,', used.size, 'public names and', commands.size, 'commands checked')
}

if (import.meta.main) check()
