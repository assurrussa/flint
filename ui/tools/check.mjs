import { spawn } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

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
const serial = process.env.FLINT_TEST_SERIAL === '1'
const tasks = [
  () => run(tscBin, ['--noEmit']),
  () => run(process.execPath, ['--test', ...tests]),
]
const results = serial ? [await tasks[0](), await tasks[1]()] : await Promise.all(tasks.map(fn => fn()))
let failed = false
for (const result of results) {
  if (result.output) process.stdout.write(result.output)
  if (result.code !== 0) failed = true
}
if (failed) process.exit(1)
