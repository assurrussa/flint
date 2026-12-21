// Compare the working tree to an explicit, immutable local Git revision.
// Use trusted revisions only. Browser probes execute the base consumer and workspace reader.
import { execFileSync } from 'node:child_process'
import { copyFileSync, cpSync, existsSync, readdirSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { compare, checkSDK, checkPackedSDK } from './api-contract.mjs'

const root = fileURLToPath(new URL('../..', import.meta.url))
const ui = join(root, 'ui')
const go = process.env.GO || 'go'
const reports = resolve(process.env.FLINT_REPORT_DIR || tmpdir())
const writeJSON = (path, value) => writeFileSync(path, JSON.stringify(value, null, 2) + '\n')
const output = (cmd, args, options) => execFileSync(cmd, args, { cwd: root, encoding: 'utf8', maxBuffer: 16 << 20, ...options })
const report = { base: null, packages: {}, archives: {} }
const firstPackages = '7d9bfd5dae225004090072ccf6229d2818a64de8' // first release-shaped DraftList consumers

function packageBaseline(work, base) {
  const requested = process.env.FLINT_API_COMPONENT_BASE
  report.packageBase = requested
    ? output('git', ['rev-parse', '--verify', '--end-of-options', requested + '^{commit}']).trim()
    : output('git', ['merge-base', firstPackages, report.base]).trim() === firstPackages ? report.base : firstPackages
  output('git', ['merge-base', '--is-ancestor', report.packageBase, report.head])
  if (report.packageBase === report.base) return base
  const dir = join(work, 'packages')
  mkdirSync(dir)
  const archive = join(work, 'packages.tar')
  output('git', ['archive', '--output=' + archive, report.packageBase, 'ui/sdk', 'ui/scaffold',
    'ui/package.json', 'ui/dist', 'testdata/docs/ui'])
  output('tar', ['-xf', archive, '-C', dir])
  return dir
}

function packed(work, dir, source) {
  for (const client of ['react', 'vue']) {
    for (const standalone of [false, true]) {
      const id = client + (standalone ? '-components' : '')
      const name = '@assurrussa/flint-' + id
      const stage = join(work, 'packed', id)
      const { result, before, after, evidence } = checkPackedSDK(stage, ui, join(source, 'ui'), client, standalone)
      report.archives[name] = { ...evidence, status: result.status }
      writeJSON(join(dir, id + '-archive.json'), { result, before, after, evidence })
      if (result.diagnostics) {
        console.error(id, result.diagnostics.join('\n'))
        if (before) copyFileSync(join(stage, 'compare.ts'), join(dir, id + '-archive-probes.ts'))
      }
      const existing = report.packages[name]
      if (!existing) report.packages[name] = result
      else if (result.status !== 'compatible') {
        if (existing.status !== 'breaking') existing.status = result.status
        for (const key of ['added', 'changed', 'removed']) {
          existing[key] = [...new Set([...existing[key], ...result[key]])]
        }
      }
    }
  }
}

function goAPI(checker, tree, cache) {
  const env = { ...process.env, GOWORK: 'off' }
  if (cache) env.GOCACHE = cache
  const collect = cwd => {
    const input = output(go, ['list', '-mod=readonly', '-export', '-deps', '-f',
      '{{.ImportPath}}|{{.Name}}|{{.Export}}', './...'], { cwd, env })
    return JSON.parse(output(checker, [], { input }))
  }
  const result = collect(tree)
  const integrations = join(tree, 'integrations')
  if (!existsSync(integrations)) return result
  for (const dir of readdirSync(integrations).sort()) {
    const folder = join(integrations, dir)
    if (!existsSync(join(folder, 'go.mod'))) continue
    const prefix = 'github.com/assurrussa/flint/integrations/' + dir
    const packages = collect(folder)
    if (!packages[prefix]) throw Error('Missing public package ' + prefix)
    for (const [name, api] of Object.entries(packages)) {
      if (name === prefix || name.startsWith(prefix + '/')) result[name] = api
    }
  }
  return result
}

function grid(work, base) {
  // Run unchanged standalone wrappers against the candidate rendering code.
  const oldUI = join(base, 'ui')
  const stage = join(work, 'browser/ui')
  mkdirSync(join(stage, 'tools'), { recursive: true })
  cpSync(join(oldUI, 'testdata/datagrid'), join(stage, 'testdata/datagrid'), { recursive: true })
  cpSync(join(ui, 'src/datagrid'), join(stage, 'src/datagrid'), { recursive: true })
  symlinkSync(join(ui, 'node_modules'), join(stage, 'node_modules'))
  symlinkSync(join(root, 'examples'), join(stage, '../examples'))
  copyFileSync(join(ui, 'tools/test-datagrid-browser.mjs'), join(stage, 'tools/test-datagrid-browser.mjs'))
  execFileSync(process.execPath, [join(stage, 'tools/test-datagrid-browser.mjs')], { stdio: 'inherit' })
  // Keep Vite's development environment out of the subsequent Catalog production build.
  execFileSync(process.execPath, [join(ui, 'tools/test-api-grid-workspace.mjs'), stage, oldUI, ui], { stdio: 'inherit' })
  report.grid = ['react', 'vue', 'layout.columns', 'narrowMode']
}

function check(work, dir) {
  const ref = process.env.FLINT_API_BASE || '67f059812fed4ba8ff5fe4c2297b46d6592c59cc'
  report.base = output('git', ['rev-parse', '--verify', '--end-of-options', ref + '^{commit}']).trim()
  report.head = output('git', ['rev-parse', 'HEAD']).trim()
  report.dirty = Boolean(output('git', ['status', '--porcelain']))
  const base = join(work, 'base')
  mkdirSync(base)
  const archive = join(work, 'base.tar')
  output('git', ['archive', '--output=' + archive, report.base])
  output('tar', ['-xf', archive, '-C', base])
  symlinkSync(join(ui, 'node_modules'), join(work, 'node_modules'))
  symlinkSync(ui, join(work, 'candidate'))
  if (process.argv.includes('--grid')) return grid(work, base)
  const packageBase = packageBaseline(work, base)
  if (process.argv.includes('--consumers')) {
    grid(work, base)
    const old = process.env.FLINT_API_CATALOG_BASE || report.base
    report.catalogBase = output('git', ['rev-parse', '--verify', '--end-of-options', old + '^{commit}']).trim()
    execFileSync('sh', ['web/test-clean-consumer.sh', 'catalog'], {
      cwd: join(root, 'examples/starter'), stdio: 'inherit',
      env: { ...process.env, FLINT_TEST_CATALOG_UPGRADE_FROM: report.catalogBase, GOCACHE: join(work, 'build-cache') },
    })
    const evidence = join(dir, 'upgrade.json')
    execFileSync('python3', ['-B', join(root, 'scripts/docs-ui.py'), '--source', packageBase,
      '--upgrade-report', evidence], { cwd: root, stdio: 'inherit' })
    report.archives = JSON.parse(readFileSync(evidence, 'utf8'))
    for (const client of ['react', 'vue']) {
      for (const suffix of ['', '-components']) {
        const name = '@assurrussa/flint-' + client + suffix
        const proof = report.archives[name]
        if (!proof?.before || !proof?.after || !proof.before.sourceSHA256 ||
            proof.before.sourceSHA256 !== proof.after.sourceSHA256) {
          throw new Error('Missing or changed host for ' + name)
        }
      }
    }
    return
  }
  const checker = join(work, 'apicheck')
  output(go, ['build', '-mod=readonly', '-o', checker, './internal/apicheck'], { env: { ...process.env, GOWORK: 'off' } })
  // The declaration inventory treats additional struct fields as additive.
  // Keep the migration example buildable before and after the change.
  for (const cwd of [base, root]) {
    const env = { ...process.env, GOWORK: 'off' }
    if (cwd === base) env.GOCACHE = join(work, 'build-cache')
    output(go, ['build', '-buildvcs=false', '-mod=readonly', join(root, 'testdata/upgrade/caller/keyed.go')], { cwd, env })
  }
  const before = goAPI(checker, base, join(work, 'build-cache'))
  const after = goAPI(checker, root)
  for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
    report.packages[name] = compare(before[name] ?? {}, after[name] ?? {})
  }
  writeJSON(join(dir, 'go-base.json'), before)
  writeJSON(join(dir, 'go-candidate.json'), after)
  for (const client of ['react', 'vue']) {
    const { result, before: apiBase, after: apiCandidate } = checkSDK(work, ui, client)
    report.packages['@assurrussa/flint-' + client] = result
    writeJSON(join(dir, client + '.json'), { before: apiBase, after: apiCandidate })
    if (result.diagnostics) {
      console.error(client, result.diagnostics.join('\n'))
      copyFileSync(join(work, 'compare.ts'), join(dir, client + '-probes.ts'))
    }
  }
  packed(work, dir, packageBase)
  for (const [name, result] of Object.entries(report.packages)) {
    console.log(result.status, name, ...result.removed, ...result.changed)
    if (result.status === 'breaking') process.exitCode = 1
  }
}

mkdirSync(reports, { recursive: true })
const dir = mkdtempSync(join(reports, 'flint-api-'))
const work = mkdtempSync(join(tmpdir(), 'flint-api-work-'))
try {
  check(work, dir)
  const additive = Object.values(report.packages).some(item => item.status === 'additive')
  report.status = process.exitCode ? 'breaking' : additive ? 'additive' : 'compatible'
} catch (error) {
  report.status = 'unverified'
  console.error(error.message)
  process.exitCode = 1
} finally {
  writeJSON(join(dir, 'report.json'), report)
  console.log('API report:', join(dir, 'report.json'))
  rmSync(work, { recursive: true, force: true })
}
