import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'

const limits = {
  react: { entry: 405_000, login: 405_000, list: 850_000, form: 775_000 },
  vue: { entry: 405_000, login: 405_000, list: 780_000, form: 665_000 },
}

// Count each static dependency once per cold visit. The page resolver also
// requests flint-core alongside authenticated pages, even for custom pages.
export function checkBundleSizes(directory) {
  const { client } = JSON.parse(readFileSync(join(directory, 'flint-manifest.json'), 'utf8'))
  const assets = join(directory, 'assets')
  const files = readdirSync(assets)
  const graph = new Map()
  function dependencies(path) {
    if (graph.has(path)) return graph.get(path)
    assert.doesNotMatch(basename(path), /^(richtext-tiptap|tus-upload|markdown-editor|code-editor)-/)
    const source = readFileSync(path, 'utf8')
    const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, false, ts.ScriptKind.JS)
    const imports = []
    for (const statement of file.statements) {
      if (!ts.isImportDeclaration(statement) && !ts.isExportDeclaration(statement)) continue
      const specifier = statement.moduleSpecifier
      if (specifier && ts.isStringLiteral(specifier) && specifier.text.startsWith('.')) {
        imports.push(join(dirname(path), specifier.text))
      }
    }
    const node = { imports, size: Buffer.byteLength(source) }
    graph.set(path, node)
    return node
  }
  function measure(route, ...chunks) {
    const seen = new Set()
    function visit(path) {
      if (seen.has(path)) return 0
      seen.add(path)
      if (route === 'login') assert.doesNotMatch(basename(path), /^flint-core-/)
      const { size, imports } = dependencies(path)
      return imports.reduce((total, dependency) => total + visit(dependency), size)
    }
    let bytes = visit(join(directory, 'app.js'))
    for (const chunk of chunks) {
      const names = files.filter(file => file.startsWith(chunk + '-') && file.endsWith('.js'))
      assert.equal(names.length, 1, 'Expected one ' + chunk + ' chunk')
      bytes += visit(join(assets, names[0]))
    }
    const budget = limits[client][route]
    assert.ok(bytes <= budget, `${client} ${route} total ${bytes} bytes, limit ${budget}`)
    return bytes
  }
  return {
    entry: measure('entry'),
    login: measure('login', 'GuestPage'),
    list: measure('list', 'flint-core', 'IndexPage'),
    form: measure('form', 'flint-core', 'FormPage'),
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log('Flint JS bytes', checkBundleSizes(resolve(process.argv[2] ?? 'dist')))
}
