import { spawn } from 'node:child_process'
import { mkdirSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

// npm can add NODE_OPTIONS from .npmrc after the outer runner checked its environment.
// Node joins quoted fragments and consumes escapes inside them.
const nodeOptions = (process.env.NODE_OPTIONS ?? '').replaceAll(/["\\]/g, '').replaceAll('_', '-')
const selection = /^--(?:test-(?:name-pattern|skip-pattern|only|shard|rerun-failures|tag-filter)|experimental-test-tag-filter)$/
if (nodeOptions.split(/[\s="']+/).some(flag => selection.test(flag))) {
  throw new Error('NODE_OPTIONS can change test selection. Run the full UI suite without filters.')
}

const uiRoot = fileURLToPath(new URL('..', import.meta.url))
const tests = readdirSync(new URL('.', import.meta.url))
  .filter(name => name.endsWith('.test.ts'))
  .sort()
  .map(name => 'tools/' + name)

function run(cmd, args) {
  return new Promise(resolve => {
    const child = spawn(cmd, args, { cwd: uiRoot, stdio: ['ignore', 'pipe', 'pipe'] })
    const chunks = []
    child.stdout.on('data', chunk => chunks.push(chunk))
    child.stderr.on('data', chunk => chunks.push(chunk))
    child.on('close', code => resolve({ code: code ?? 1, output: Buffer.concat(chunks).toString('utf8') }))
  })
}

const tscBin = fileURLToPath(new URL('../node_modules/.bin/vue-tsc', import.meta.url))
const incrementalTS = process.env.FLINT_UI_INCREMENTAL_TS === '1'
if (incrementalTS) mkdirSync(join(uiRoot, 'node_modules/.cache'), { recursive: true })
const tscArgs = incrementalTS
  ? ['--noEmit', '--incremental', '--tsBuildInfoFile', 'node_modules/.cache/flint-fast.tsbuildinfo']
  : ['--noEmit']
const serial = process.env.FLINT_TEST_SERIAL === '1'
const tasks = [
  () => run(tscBin, tscArgs),
  () => run(process.execPath, ['--test', ...tests]),
]
const results = serial ? [await tasks[0](), await tasks[1]()] : await Promise.all(tasks.map(fn => fn()))
let failed = false
for (const result of results) {
  if (result.output) process.stdout.write(result.output)
  if (result.code !== 0) failed = true
}
if (failed) process.exit(1)
