// Compare the working tree to an explicit, immutable local Git revision.
// Use trusted revisions only. Browser probes execute the base consumer and workspace reader.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { copyFileSync, cpSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { compare, checkSDK } from './api-contract.mjs'

const root = fileURLToPath(new URL('../..', import.meta.url))
const ui = join(root, 'ui')
const go = process.env.GO || 'go'
const reports = resolve(process.env.FLINT_REPORT_DIR || tmpdir())
const writeJSON = (path, value) => writeFileSync(path, JSON.stringify(value, null, 2) + '\n')
const output = (cmd, args, options) => execFileSync(cmd, args, { cwd: root, encoding: 'utf8', maxBuffer: 16 << 20, ...options })
const report = { base: null, packages: {} }

function goAPI(checker, tree, cache) {
  const env = { ...process.env, GOWORK: 'off' }
  if (cache) env.GOCACHE = cache
  const input = output(go, ['list', '-mod=readonly', '-export', '-deps', '-f',
    '{{.ImportPath}}|{{.Name}}|{{.Export}}', './...'], { cwd: tree, env })
  return JSON.parse(output(checker, [], { input }))
}

async function grid(work, base) {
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
  const prefs = { layout: { columns: [{ key: 'city', width: 123 }, { key: 'team', hidden: true }] }, narrowMode: 'summary' }
  const props = { workspace: { entries: { 'grid:directory': { value: prefs, revision: '3' } } } }
  const oldGrid = await import(join(oldUI, 'src/shared/gridViews.ts'))
  const newGrid = await import(join(ui, 'src/shared/gridViews.ts'))
  assert.deepEqual(oldGrid.readGridWorkspace(props, 'directory'), prefs)
  assert.deepEqual(newGrid.readGridWorkspace(props, 'directory'), prefs)
  report.grid = ['react', 'vue', 'layout.columns', 'narrowMode']
}

async function check(work, dir) {
  const ref = process.env.FLINT_API_BASE || 'bd55f25'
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
  if (process.argv.includes('--consumers')) {
    await grid(work, base)
    const old = process.env.FLINT_API_CATALOG_BASE || '72b814a'
    report.catalogBase = output('git', ['rev-parse', '--verify', '--end-of-options', old + '^{commit}']).trim()
    execFileSync('sh', ['web/test-clean-consumer.sh', 'catalog'], {
      cwd: join(root, 'examples/starter'), stdio: 'inherit',
      env: { ...process.env, FLINT_TEST_CATALOG_UPGRADE_FROM: report.catalogBase, GOCACHE: join(work, 'build-cache') },
    })
    return
  }
  const checker = join(work, 'apicheck')
  output(go, ['build', '-mod=readonly', '-o', checker, './internal/apicheck'], { env: { ...process.env, GOWORK: 'off' } })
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
  for (const [name, result] of Object.entries(report.packages)) {
    console.log(result.status, name, ...result.removed, ...result.changed)
    if (result.status === 'breaking') process.exitCode = 1
  }
}

mkdirSync(reports, { recursive: true })
const dir = mkdtempSync(join(reports, 'flint-api-'))
const work = mkdtempSync(join(tmpdir(), 'flint-api-work-'))
try {
  await check(work, dir)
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
