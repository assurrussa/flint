import { execFileSync, spawn, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import ts from 'typescript'

export function referenceVersion(clients, expected = clients[0]?.identity.version) {
  for (const { client, identity, bundle } of clients) {
    if (!expected || identity.version !== expected || bundle.sdkVersion !== expected) {
      throw new Error('Mismatched SDK version for ' + client + '. Run make ui-build with the selected FLINT_SDK_VERSION.')
    }
  }
  return expected
}

export function compare(before, after) {
  const removed = Object.keys(before).filter(key => !Object.hasOwn(after, key))
  const changed = Object.keys(before).filter(key => Object.hasOwn(after, key) && before[key] !== after[key])
  const added = Object.keys(after).filter(key => !Object.hasOwn(before, key))
  const status = removed.length || changed.length ? 'breaking' : added.length ? 'additive' : 'compatible'
  return { status, removed, changed, added }
}

// Use TypeScript to discover re-exported types, including generic aliases.
// vue-tsc subsequently compares both revisions in one program with actual SFC types.
export function sdkExports(dir, client, manifestKeys, visit) {
  const entries = {
    '.': client === 'react' ? 'src/react/index.tsx' : 'src/vue/index.ts',
    './build': 'tools/build.d.mts',
    './datagrid': client === 'react' ? 'src/datagrid/react/DataGrid.tsx' : 'src/datagrid/vue/index.ts',
  }
  if (Object.hasOwn(manifestKeys, 'exports:./controllers')) {
    entries['./controllers'] = client === 'react' ? 'src/react/controllers.ts' : 'src/vue/controllers.ts'
  }
  // A baseline predating standalone forms has no such source entry.
  if (Object.hasOwn(manifestKeys, 'exports:./form')) {
    entries['./form'] = client === 'react' ? 'src/form/react/Form.tsx' : 'src/form/vue/index.ts'
  }
  return readExports(dir, entries, visit)
}

function readExports(dir, entries, visit) {
  const paths = Object.values(entries).map(file => join(dir, file))
  const program = ts.createProgram(paths, {
    module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler,
    jsx: ts.JsxEmit.ReactJSX, allowImportingTsExtensions: true, noEmit: true,
  })
  const checker = program.getTypeChecker()
  const exports = {}
  const parameters = {}
  for (const [entry, file] of Object.entries(entries)) {
    const source = program.getSourceFile(join(dir, file))
    if (!source?.symbol) throw new Error('Missing SDK entry ' + file)
    for (const symbol of checker.getExportsOfModule(source.symbol)) {
      const target = symbol.flags & ts.SymbolFlags.Alias ? checker.getAliasedSymbol(symbol) : symbol
      const decl = target.declarations?.find(node => ts.isInterfaceDeclaration(node) || ts.isTypeAliasDeclaration(node))
      // Plain TypeScript cannot resolve a type declared inside an SFC.
      const typeOnly = symbol.declarations?.some(d => d.isTypeOnly || d.parent?.parent?.isTypeOnly)
      const key = entry + ':' + symbol.name
      exports[key] = decl || typeOnly ? 'type' : 'value'
      visit?.({ entry, source, symbol, target, checker, kind: exports[key] })
      if (decl?.typeParameters) parameters[key] = decl.typeParameters
    }
  }
  return { entries, exports, parameters }
}

export function manifest(dir, client, standalone = false, requireForm = false, requireUI = false) {
  const id = 'flint-' + client + (standalone ? '-components' : '')
  const archive = join(dir, 'sdk', id + '.tgz')
  const sdk = JSON.parse(execFileSync('tar', ['-xOf', archive, 'package/package.json']))
  const files = new Set(execFileSync('tar', ['-tzf', archive], { encoding: 'utf8' }).split('\n'))
  const bundle = standalone ? {} : JSON.parse(readFileSync(join(dir, 'dist', client, 'flint-manifest.json'), 'utf8'))
  const keys = { package: sdk.name }
  if (standalone) {
    keys.framework = sdk.peerDependencies?.[client]
  } else {
    keys.client = bundle.client
    keys.contract = bundle.contract
  }
  for (const [name, enabled] of Object.entries(bundle)) {
    if (enabled === true) keys['capability:' + name] = true
  }
  const problems = []
  if (sdk.name !== '@assurrussa/' + id || !sdk.version) problems.push('Invalid SDK identity: ' + id)
  const hasUI = requireUI || Object.hasOwn(sdk.exports ?? {}, './ui')
  if (standalone) {
    if (!keys.framework || Object.keys(sdk.peerDependencies).length !== 1 || Object.keys(sdk.dependencies ?? {}).length) {
      problems.push(id + ' must only require ' + client)
    }
    const styles = hasUI ? ['datagrid.css', 'form.css', 'ui.css'] : ['datagrid.css', 'form.css']
    for (const file of styles) {
      if (!files.has('package/' + file)) problems.push(id + ' missing ' + file)
    }
  }
  for (const [entry, spec] of Object.entries(sdk.exports ?? {})) {
    keys['exports:' + entry] = Object.keys(spec ?? {}).sort().join(',')
  }
  // The two conditions can share a target. Validate each in this archive,
  // even when both revisions still expose the exact same export map.
  const entries = standalone ? ['.', './datagrid'] : ['.', './build', './datagrid']
  if (!standalone && Object.hasOwn(sdk.exports ?? {}, './controllers')) entries.push('./controllers')
  if (standalone && hasUI) entries.push('./ui')
  if (standalone || requireForm || Object.hasOwn(sdk.exports ?? {}, './form')) entries.push('./form')
  for (const entry of entries) {
    for (const condition of ['types', 'import']) {
      const target = sdk.exports?.[entry]?.[condition]
      if (typeof target !== 'string' || !target.startsWith('./') || target.endsWith('/') || target.split('/').includes('..') ||
          !files.has('package/' + target.slice(2))) {
        problems.push(client + ' missing ' + entry + ' ' + condition + ' target: ' + String(target))
        continue
      }
      keys['exports:' + entry + ':' + condition] = target
    }
  }
  for (const section of ['pages', 'components', 'slots']) {
    for (const key of bundle[section] ?? []) keys[section + ':' + key] = true
  }
  const digest = createHash('sha256').update(readFileSync(archive)).digest('hex')
  return { keys, problems, entries, archive, identity: { version: sdk.version, sha256: digest } }
}

// Check every arity accepted by the old declaration, including omitted defaults.
// Using any for the payload would conceal a change from T to T | string.
function typeArguments(before, key, prefix) {
  const params = before.parameters[key] ?? []
  const entry = key.split(':')[0]
  const args = params.map(({ constraint }, i) => {
    const sample = '{ probe' + i + ': number }'
    if (!constraint) return sample
    if (ts.isTypeReferenceNode(constraint) && ts.isIdentifier(constraint.typeName) && !constraint.typeArguments) {
      const name = constraint.typeName.text
      if (before.exports[entry + ':' + name] === 'type') return prefix + 'Old.' + name + ' & ' + sample
    }
    return 'any'
  })
  const variants = []
  for (let i = args.length; i >= 0; i--) {
    variants.push(i ? '<' + args.slice(0, i).join(', ') + '>' : '')
    if (!params[i - 1]?.default) break
  }
  return variants
}

function probes(before, after) {
  const lines = [
    'type Accept<T, U extends T> = U',
    'type Args<T> = T extends (...args: infer A) => unknown ? A : never',
    'type Inputs<T> = T extends abstract new (...args: any) => { $props: infer Props } ? Props : T extends (props: infer Props, ...args: any) => any ? Props : never',
  ]
  let n = 0
  for (const [entry, file] of Object.entries(before.entries)) {
    if (!after.entries[entry]) continue // compare() already reports the removed entry.
    const prefix = 'Entry' + n++
    lines.push("import type * as " + prefix + "Old from './base/ui/" + file + "'")
    lines.push("import type * as " + prefix + "New from './candidate/" + after.entries[entry] + "'")
    for (const [key, kind] of Object.entries(before.exports)) {
      const [path, name] = key.split(':')
      if (path !== entry) continue
      const id = prefix + '_' + name
      const old = prefix + 'Old.' + name
      const next = prefix + 'New.' + name
      if (kind === 'value') {
        lines.push('type ' + id + ' = Accept<typeof ' + old + ', typeof ' + next + '>')
        // A function with fewer arguments is assignable but rejects existing calls.
        lines.push('type ' + id + 'Args = Accept<Args<typeof ' + next + '>, Args<typeof ' + old + '>>')
        if (!/^[A-Z]/.test(name)) continue
      }
      for (const [i, args] of typeArguments(before, key, prefix).entries()) {
        const a = kind === 'value' ? 'Inputs<typeof ' + old + '>' : old + args
        const b = kind === 'value' ? 'Inputs<typeof ' + next + '>' : next + args
        lines.push('type ' + id + 'Input' + i + ' = Accept<' + b + ', ' + a + '>')
        lines.push('type ' + id + 'Output' + i + ' = Accept<' + a + ', ' + b + '>')
        lines.push('type ' + id + 'Keys' + i + ' = Accept<keyof ' + b + ', keyof ' + a + '>')
      }
    }
  }
  return lines.join('\n') + '\n'
}

export function checkSDK(work, ui, client) {
  const base = join(work, 'base/ui')
  const candidate = join(work, 'candidate')
  const previous = manifest(base, client)
  if (previous.problems.length) throw new Error('Invalid SDK base: ' + previous.problems.join(', '))
  const current = manifest(candidate, client)
  const before = sdkExports(base, client, previous.keys)
  const after = sdkExports(candidate, client, current.keys)
  return compareEntries(work, ui, previous, current, before, after)
}

export function checkSDKAsync(work, ui, client) {
  const base = join(work, 'base/ui')
  const candidate = join(work, 'candidate')
  const previous = manifest(base, client)
  if (previous.problems.length) throw new Error('Invalid SDK base: ' + previous.problems.join(', '))
  const current = manifest(candidate, client)
  const before = sdkExports(base, client, previous.keys)
  const after = sdkExports(candidate, client, current.keys)
  return compareEntriesAsync(work, ui, previous, current, before, after)
}

// Compare the actual published type entry points as well as the source
// inventory. Both trees resolve peers from the same pinned toolchain.
export function checkPackedSDK(work, ui, baseUI, client, standalone) {
  const previous = manifest(baseUI, client, standalone, true, false)
  const current = manifest(ui, client, standalone, true, standalone)
  if (previous.problems.length) throw new Error('Invalid comparison archive: ' + previous.problems.join(', '))
  const evidence = { before: previous.identity, after: current.identity }
  if (current.problems.length) {
    return { result: { ...compare(previous.keys, current.keys), status: 'breaking', diagnostics: current.problems }, evidence }
  }
  const unpack = (item, path) => {
    const dir = join(work, path)
    mkdirSync(dir, { recursive: true })
    execFileSync('tar', ['-xzf', item.archive, '-C', dir, '--strip-components=1'])
    const entries = Object.fromEntries(item.entries.map(key => [key, item.keys['exports:' + key + ':types'].slice(2)]))
    return readExports(dir, entries)
  }
  const before = unpack(previous, 'base/ui')
  const after = unpack(current, 'candidate')
  return { ...compareEntries(work, ui, previous, current, before, after), evidence }
}

export async function checkPackedSDKAsync(work, ui, baseUI, client, standalone) {
  const previous = manifest(baseUI, client, standalone, true, false)
  const current = manifest(ui, client, standalone, true, standalone)
  if (previous.problems.length) throw new Error('Invalid comparison archive: ' + previous.problems.join(', '))
  const evidence = { before: previous.identity, after: current.identity }
  if (current.problems.length) {
    return { result: { ...compare(previous.keys, current.keys), status: 'breaking', diagnostics: current.problems }, evidence }
  }
  const unpack = (item, path) => {
    const dir = join(work, path)
    mkdirSync(dir, { recursive: true })
    execFileSync('tar', ['-xzf', item.archive, '-C', dir, '--strip-components=1'])
    const entries = Object.fromEntries(item.entries.map(key => [key, item.keys['exports:' + key + ':types'].slice(2)]))
    return readExports(dir, entries)
  }
  const before = unpack(previous, 'base/ui')
  const after = unpack(current, 'candidate')
  return { ...await compareEntriesAsync(work, ui, previous, current, before, after), evidence }
}

function writeCompareConfig(work, ui, before, after) {
  writeFileSync(join(work, 'compare.ts'), probes(before, after))
  writeFileSync(join(work, 'tsconfig.json'), JSON.stringify({
    extends: join(ui, 'tsconfig.json'),
    compilerOptions: { paths: {} },
    include: ['compare.ts', 'candidate/src/shared/virtual.d.ts'],
  }))
}

function compareEntries(work, ui, previous, current, before, after) {
  const oldAPI = { ...before.exports, ...previous.keys }
  const newAPI = { ...after.exports, ...current.keys }
  const result = compare(oldAPI, newAPI)
  writeCompareConfig(work, ui, before, after)
  const check = spawnSync(join(ui, 'node_modules/.bin/vue-tsc'), ['--noEmit', '--pretty', 'false'], { cwd: work, encoding: 'utf8' })
  if (check.error || check.signal) throw check.error || new Error('vue-tsc interrupted')
  if (check.status || current.problems.length) {
    result.status = 'breaking'
    result.diagnostics = [...current.problems, ...(check.stdout + check.stderr).split('\n').slice(0, 24)]
  }
  return { result, before: oldAPI, after: newAPI }
}

function compareEntriesAsync(work, ui, previous, current, before, after) {
  const oldAPI = { ...before.exports, ...previous.keys }
  const newAPI = { ...after.exports, ...current.keys }
  const result = compare(oldAPI, newAPI)
  writeCompareConfig(work, ui, before, after)
  return new Promise((resolve, reject) => {
    const child = spawn(join(ui, 'node_modules/.bin/vue-tsc'), ['--noEmit', '--pretty', 'false'], { cwd: work, stdio: ['ignore', 'pipe', 'pipe'] })
    const chunks = []
    child.stdout.on('data', chunk => chunks.push(chunk))
    child.stderr.on('data', chunk => chunks.push(chunk))
    child.on('error', reject)
    child.on('close', (code, signal) => {
      if (signal) return reject(new Error('vue-tsc interrupted'))
      if (code || current.problems.length) {
        result.status = 'breaking'
        result.diagnostics = [...current.problems, ...Buffer.concat(chunks).toString('utf8').split('\n').slice(0, 24)]
      }
      resolve({ result, before: oldAPI, after: newAPI })
    })
  })
}
