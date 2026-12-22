import { execFileSync } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { componentPackage } from './component-package.mjs'
import { buildSdkPackage } from './sdk.mjs'

const root = fileURLToPath(new URL('..', import.meta.url))
const sdkOutput = join(root, 'sdk')
const packagesOutput = join(root, 'packages')
const temp = await mkdtemp(join(tmpdir(), 'flint-sdk-'))

async function writeAndPack(name, files) {
  const pkgDir = join(packagesOutput, name)
  await rm(pkgDir, { recursive: true, force: true })
  await mkdir(pkgDir, { recursive: true })
  for (const [file, data] of files) {
    const path = join(pkgDir, file)
    await mkdir(dirname(path), { recursive: true })
    await writeFile(path, data)
  }
  const result = execFileSync('npm', ['pack', '--json', '--ignore-scripts', '--cache', join(temp, 'npm-cache')], {
    cwd: pkgDir,
    encoding: 'utf8',
  })
  const [{ filename }] = JSON.parse(result)
  const archive = join(pkgDir, filename)
  await copyFile(archive, join(sdkOutput, name + '.tgz'))
  await rm(archive, { force: true })
  return pkgDir
}

try {
  await mkdir(sdkOutput, { recursive: true })
  await mkdir(packagesOutput, { recursive: true })
  for (const client of ['react', 'vue']) {
    const name = 'flint-' + client
    await writeAndPack(name + '-components', await componentPackage(root, client, temp))
    const { files } = await buildSdkPackage(root, client, temp)
    await writeAndPack(name, files)
  }
} finally {
  await rm(temp, { recursive: true, force: true })
}
