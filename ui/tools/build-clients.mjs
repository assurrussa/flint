import { spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const uiRoot = fileURLToPath(new URL('..', import.meta.url))
const viteBin = fileURLToPath(new URL('../node_modules/.bin/vite', import.meta.url))

function buildMode(mode) {
  return new Promise(resolve => {
    const child = spawn(viteBin, ['build', '--mode', mode], { cwd: uiRoot, stdio: ['ignore', 'pipe', 'pipe'] })
    const chunks = []
    child.stdout.on('data', chunk => chunks.push(chunk))
    child.stderr.on('data', chunk => chunks.push(chunk))
    child.on('close', code => resolve({ code: code ?? 1, output: Buffer.concat(chunks).toString('utf8') }))
  })
}

const serial = process.env.FLINT_TEST_SERIAL === '1'
const results = serial
  ? [await buildMode('react'), await buildMode('vue')]
  : await Promise.all(['react', 'vue'].map(buildMode))

let failed = false
for (const result of results) {
  if (result.output) process.stdout.write(result.output)
  if (result.code !== 0) failed = true
}
if (failed) process.exit(1)
