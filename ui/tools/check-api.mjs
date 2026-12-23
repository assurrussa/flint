// Compare the working tree to an explicit, immutable local Git revision.
// Use trusted revisions only. Browser probes execute the base consumer and workspace reader.
import { execFile, execFileSync, spawn } from 'node:child_process'
import { copyFileSync, cpSync, existsSync, readdirSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { compare, checkSDK, checkSDKAsync, checkPackedSDK, checkPackedSDKAsync } from './api-contract.mjs'

const root = fileURLToPath(new URL('../..', import.meta.url))
const ui = join(root, 'ui')
const go = process.env.GO || 'go'
const serial = process.env.FLINT_TEST_SERIAL === '1'
const reports = resolve(process.env.FLINT_REPORT_DIR || tmpdir())
const writeJSON = (path, value) => writeFileSync(path, JSON.stringify(value, null, 2) + '\n')
const output = (cmd, args, options) => execFileSync(cmd, args, { cwd: root, encoding: 'utf8', maxBuffer: 16 << 20, ...options })
const report = { base: null, packages: {}, archives: {} }
const firstPackages = '7d9bfd5dae225004090072ccf6229d2818a64de8' // first release-shaped DraftList consumers

function outputAsync(cmd, args, options = {}) {
  return new Promise((resolvePromise, reject) => {
    const child = execFile(cmd, args, { cwd: root, encoding: 'utf8', maxBuffer: 16 << 20, ...options }, (error, stdout, stderr) => {
      if (error) {
        error.stdout = stdout
        error.stderr = stderr
        return reject(error)
      }
      resolvePromise(stdout)
    })
    if (options.input !== undefined) {
      child.stdin.end(options.input)
    }
  })
}

function runBuffered(cmd, args, options = {}) {
  return new Promise((resolvePromise, reject) => {
    const child = spawn(cmd, args, { cwd: root, stdio: ['ignore', 'pipe', 'pipe'], ...options })
    const chunks = []
    child.stdout.on('data', chunk => chunks.push(chunk))
    child.stderr.on('data', chunk => chunks.push(chunk))
    child.on('error', reject)
    child.on('close', code => resolvePromise({ code: code ?? 1, output: Buffer.concat(chunks).toString('utf8') }))
  })
}

async function mapPool(items, limit, fn) {
  if (serial || limit <= 1) {
    const out = []
    for (const item of items) out.push(await fn(item))
    return out
  }
  const out = new Array(items.length)
  let next = 0
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (next < items.length) {
      const idx = next++
      out[idx] = await fn(items[idx])
    }
  }))
  return out
}

function ensureUIArtifacts(tree, rev) {
  const sdkCheck = join(tree, 'ui/sdk/flint-react.tgz')
  const distCheck = join(tree, 'ui/dist/react/flint-manifest.json')
  if (existsSync(sdkCheck) && existsSync(distCheck)) return
  const headUITree = output('git', ['rev-parse', 'HEAD:ui']).trim()
  const revUITree = output('git', ['rev-parse', '--verify', '--end-of-options', rev + ':ui']).trim()
  const uiClean = !output('git', ['status', '--porcelain', '--', 'ui']).trim()
  if (revUITree === headUITree && uiClean &&
      existsSync(join(ui, 'sdk/flint-react.tgz')) &&
      existsSync(join(ui, 'dist/react/flint-manifest.json'))) {
    for (const sub of ['dist', 'sdk']) {
      const dst = join(tree, 'ui', sub)
      rmSync(dst, { recursive: true, force: true })
      cpSync(join(ui, sub), dst, { recursive: true })
    }
    return
  }
  const treeModules = join(tree, 'ui/node_modules')
  if (!existsSync(treeModules)) symlinkSync(join(ui, 'node_modules'), treeModules)
  const npm = process.env.NPM || 'npm'
  execFileSync(npm, ['--prefix', join(tree, 'ui'), 'run', 'build'], { cwd: root, stdio: 'inherit' })
  execFileSync(npm, ['--prefix', join(tree, 'ui'), 'run', 'pack-sdk'], { cwd: root, stdio: 'inherit' })
}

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
  output('git', ['archive', '--output=' + archive, report.packageBase, 'ui', 'testdata/docs/ui'])
  output('tar', ['-xf', archive, '-C', dir])
  ensureUIArtifacts(dir, report.packageBase)
  return dir
}

async function packed(work, dir, source) {
  const jobs = []
  for (const client of ['react', 'vue']) {
    for (const standalone of [false, true]) {
      jobs.push({ client, standalone })
    }
  }
  const results = await mapPool(jobs, 4, async ({ client, standalone }) => {
    const id = client + (standalone ? '-components' : '')
    const name = '@assurrussa/flint-' + id
    const stage = join(work, 'packed', id)
    const entry = serial
      ? checkPackedSDK(stage, ui, join(source, 'ui'), client, standalone)
      : await checkPackedSDKAsync(stage, ui, join(source, 'ui'), client, standalone)
    return { id, name, stage, ...entry }
  })
  for (const { id, name, stage, result, before, after, evidence } of results) {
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

async function goAPI(checker, tree, cache) {
  const env = { ...process.env, GOWORK: 'off' }
  if (cache) env.GOCACHE = cache
  const collect = async cwd => {
    const input = await outputAsync(go, ['list', '-mod=readonly', '-export', '-deps', '-f',
      '{{.ImportPath}}|{{.Name}}|{{.Export}}', './...'], { cwd, env })
    return JSON.parse(await outputAsync(checker, [], { input }))
  }
  const tasks = [{ prefix: null, cwd: tree }]
  const integrations = join(tree, 'integrations')
  if (existsSync(integrations)) {
    for (const dir of readdirSync(integrations).sort()) {
      const folder = join(integrations, dir)
      if (!existsSync(join(folder, 'go.mod'))) continue
      tasks.push({ prefix: 'github.com/assurrussa/flint/integrations/' + dir, cwd: folder })
    }
  }
  const collected = await mapPool(tasks, 4, async task => ({ prefix: task.prefix, packages: await collect(task.cwd) }))
  const result = {}
  for (const { prefix, packages } of collected) {
    if (!prefix) {
      Object.assign(result, packages)
      continue
    }
    if (!packages[prefix]) throw Error('Missing public package ' + prefix)
    for (const [name, api] of Object.entries(packages)) {
      if (name === prefix || name.startsWith(prefix + '/')) result[name] = api
    }
  }
  return result
}

function prepareGridStage(work, base) {
  // Run unchanged standalone wrappers against the candidate rendering code.
  const oldUI = join(base, 'ui')
  const stage = join(work, 'browser/ui')
  mkdirSync(join(stage, 'tools'), { recursive: true })
  cpSync(join(oldUI, 'testdata/datagrid'), join(stage, 'testdata/datagrid'), { recursive: true })
  cpSync(join(ui, 'src/datagrid'), join(stage, 'src/datagrid'), { recursive: true })
  symlinkSync(join(ui, 'node_modules'), join(stage, 'node_modules'))
  symlinkSync(join(root, 'examples'), join(stage, '../examples'))
  copyFileSync(join(ui, 'tools/test-datagrid-browser.mjs'), join(stage, 'tools/test-datagrid-browser.mjs'))
  return { oldUI, stage }
}

function grid(work, base) {
  const { oldUI, stage } = prepareGridStage(work, base)
  execFileSync(process.execPath, [join(stage, 'tools/test-datagrid-browser.mjs')], { stdio: 'inherit' })
  // Keep Vite's development environment out of the subsequent Catalog production build.
  execFileSync(process.execPath, [join(ui, 'tools/test-api-grid-workspace.mjs'), stage, oldUI, ui], { stdio: 'inherit' })
  report.grid = ['react', 'vue', 'layout.columns', 'narrowMode']
}

async function check(work, dir) {
  const ref = process.env.FLINT_API_BASE || '67f059812fed4ba8ff5fe4c2297b46d6592c59cc'
  report.base = output('git', ['rev-parse', '--verify', '--end-of-options', ref + '^{commit}']).trim()
  report.head = output('git', ['rev-parse', 'HEAD']).trim()
  report.dirty = Boolean(output('git', ['status', '--porcelain']))
  const base = join(work, 'base')
  mkdirSync(base)
  const archive = join(work, 'base.tar')
  output('git', ['archive', '--output=' + archive, report.base])
  output('tar', ['-xf', archive, '-C', base])
  ensureUIArtifacts(base, report.base)
  symlinkSync(join(ui, 'node_modules'), join(work, 'node_modules'))
  symlinkSync(ui, join(work, 'candidate'))
  if (process.argv.includes('--grid')) return grid(work, base)
  const packageBase = packageBaseline(work, base)
  if (process.argv.includes('--consumers')) {
    const old = process.env.FLINT_API_CATALOG_BASE || report.base
    report.catalogBase = output('git', ['rev-parse', '--verify', '--end-of-options', old + '^{commit}']).trim()
    const evidence = join(dir, 'upgrade.json')
    if (serial) {
      grid(work, base)
      execFileSync('sh', ['web/test-clean-consumer.sh', 'catalog'], {
        cwd: join(root, 'examples/starter'), stdio: 'inherit',
        env: { ...process.env, FLINT_TEST_CATALOG_UPGRADE_FROM: report.catalogBase },
      })
      execFileSync('python3', ['-B', join(root, 'scripts/docs-ui.py'), '--source', packageBase,
        '--upgrade-report', evidence], { cwd: root, stdio: 'inherit' })
    } else {
      const { oldUI, stage } = prepareGridStage(work, base)
      const [gridBrowser, gridWorkspace, catalogRun, upgradeRun] = await Promise.all([
        runBuffered(process.execPath, [join(stage, 'tools/test-datagrid-browser.mjs')]),
        runBuffered(process.execPath, [join(ui, 'tools/test-api-grid-workspace.mjs'), stage, oldUI, ui]),
        runBuffered('sh', ['web/test-clean-consumer.sh', 'catalog'], {
          cwd: join(root, 'examples/starter'),
          env: { ...process.env, FLINT_TEST_CATALOG_UPGRADE_FROM: report.catalogBase },
        }),
        runBuffered('python3', ['-B', join(root, 'scripts/docs-ui.py'), '--source', packageBase,
          '--upgrade-report', evidence], { cwd: root }),
      ])
      // Replay buffered streams sequentially so Playwright counts and archive proof lines never interleave.
      for (const [label, res] of [
        ['datagrid browser', gridBrowser],
        ['datagrid workspace', gridWorkspace],
        ['catalog consumer', catalogRun],
        ['sdk upgrade report', upgradeRun],
      ]) {
        if (res.output) process.stdout.write(res.output)
        if (res.code !== 0) throw new Error(`${label} failed with exit ${res.code}`)
      }
      report.grid = ['react', 'vue', 'layout.columns', 'narrowMode']
    }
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
  const buildChecker = () => outputAsync(go, ['build', '-mod=readonly', '-o', checker, './internal/apicheck'],
    { env: { ...process.env, GOWORK: 'off' } })
  // The declaration inventory treats additional struct fields as additive.
  // Keep the migration example buildable before and after the change.
  const buildKeyed = cwd => {
    const env = { ...process.env, GOWORK: 'off' }
    return outputAsync(go, ['build', '-buildvcs=false', '-mod=readonly', join(root, 'testdata/upgrade/caller/keyed.go')],
      { cwd, env })
  }
  if (serial) {
    await buildChecker()
    await buildKeyed(base)
    await buildKeyed(root)
  } else {
    await Promise.all([buildChecker(), buildKeyed(base), buildKeyed(root)])
  }
  const runSDKProbe = async client => {
    if (serial) {
      return { client, workDir: work, ...checkSDK(work, ui, client) }
    }
    const sdkDir = join(work, 'sdk-' + client)
    mkdirSync(sdkDir, { recursive: true })
    symlinkSync(base, join(sdkDir, 'base'))
    symlinkSync(ui, join(sdkDir, 'candidate'))
    symlinkSync(join(ui, 'node_modules'), join(sdkDir, 'node_modules'))
    return { client, workDir: sdkDir, ...await checkSDKAsync(sdkDir, ui, client) }
  }
  let before, after, sdkResults
  if (serial) {
    before = await goAPI(checker, base)
    after = await goAPI(checker, root)
    sdkResults = [await runSDKProbe('react'), await runSDKProbe('vue')]
    await packed(work, dir, packageBase)
  } else {
    const settled = await Promise.allSettled([
      goAPI(checker, base),
      goAPI(checker, root),
      Promise.all(['react', 'vue'].map(runSDKProbe)),
      packed(work, dir, packageBase),
    ])
    const rejected = settled.find(item => item.status === 'rejected')
    if (rejected) throw rejected.reason
    ;[before, after, sdkResults] = settled.map(item => item.value)
  }
  for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
    report.packages[name] = compare(before[name] ?? {}, after[name] ?? {})
  }
  writeJSON(join(dir, 'go-base.json'), before)
  writeJSON(join(dir, 'go-candidate.json'), after)
  for (const { client, workDir, result, before: apiBase, after: apiCandidate } of sdkResults) {
    const pkgName = '@assurrussa/flint-' + client
    const existing = report.packages[pkgName]
    if (!existing) {
      report.packages[pkgName] = result
    } else if (result.status !== 'compatible') {
      if (existing.status !== 'breaking') existing.status = result.status
      for (const key of ['added', 'changed', 'removed']) {
        existing[key] = [...new Set([...existing[key], ...result[key]])]
      }
    }
    writeJSON(join(dir, client + '.json'), { before: apiBase, after: apiCandidate })
    if (result.diagnostics) {
      console.error(client, result.diagnostics.join('\n'))
      copyFileSync(join(workDir, 'compare.ts'), join(dir, client + '-probes.ts'))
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
