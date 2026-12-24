import { execFile, spawn } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { componentPackage } from './component-package.mjs'
import { buildSdkPackage } from './sdk.mjs'

const execFileAsync = promisify(execFile)
const selfPath = fileURLToPath(import.meta.url)
const root = fileURLToPath(new URL('..', import.meta.url))
const sdkOutput = join(root, 'sdk')
const packagesOutput = join(root, 'packages')

function runClientProcess(client) {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [selfPath, '--client=' + client], { stdio: 'inherit' })
    child.on('error', reject)
    child.on('close', code => code === 0 ? resolve() : reject(new Error(`pack ${client} failed (${code})`)))
  })
}

async function writeAndPack(name, files, cacheDir) {
  const pkgDir = join(packagesOutput, name)
  await rm(pkgDir, { recursive: true, force: true })
  await mkdir(pkgDir, { recursive: true })
  for (const [file, data] of files) {
    const path = join(pkgDir, file)
    await mkdir(dirname(path), { recursive: true })
    await writeFile(path, data)
  }
  const { stdout } = await execFileAsync('npm', ['pack', '--json', '--ignore-scripts', '--cache', cacheDir], {
    cwd: pkgDir,
    encoding: 'utf8',
  })
  const [{ filename }] = JSON.parse(stdout)
  const archive = join(pkgDir, filename)
  await copyFile(archive, join(sdkOutput, name + '.tgz'))
  await rm(archive, { force: true })
  return pkgDir
}

async function packClient(client) {
  const temp = await mkdtemp(join(tmpdir(), `flint-sdk-${client}-`))
  try {
    const name = 'flint-' + client
    const compTemp = join(temp, 'components')
    const sdkTemp = join(temp, 'sdk')
    await mkdir(compTemp, { recursive: true })
    await mkdir(sdkTemp, { recursive: true })
    const compFiles = await componentPackage(root, client, compTemp)
    await writeAndPack(name + '-components', compFiles, join(temp, 'npm-cache-comp'))
    const { files: sdkFiles } = await buildSdkPackage(root, client, sdkTemp)
    await writeAndPack(name, sdkFiles, join(temp, 'npm-cache-sdk'))
  } finally {
    await rm(temp, { recursive: true, force: true })
  }
}

await mkdir(sdkOutput, { recursive: true })
await mkdir(packagesOutput, { recursive: true })
const clientArg = process.argv.find(arg => arg.startsWith('--client='))
if (clientArg) {
  await packClient(clientArg.slice('--client='.length))
} else if (process.env.FLINT_TEST_SERIAL === '1') {
  for (const client of ['react', 'vue']) await packClient(client)
} else {
  await Promise.all(['react', 'vue'].map(runClientProcess))
}
