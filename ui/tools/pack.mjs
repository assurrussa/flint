import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { componentPackage } from './component-package.mjs'
import { sdkPackage } from './sdk.mjs'

const root = fileURLToPath(new URL('..', import.meta.url))
const output = join(root, 'sdk')
const temp = await mkdtemp(join(tmpdir(), 'flint-sdk-'))

async function pack(name, files) {
  const stage = join(temp, name)
  for (const [file, data] of files) {
    const path = join(stage, file)
    await mkdir(dirname(path), { recursive: true })
    await writeFile(path, data)
  }
  const result = execFileSync('npm', ['pack', '--json', '--ignore-scripts', '--cache', join(temp, 'npm-cache')], {
    cwd: stage,
    encoding: 'utf8',
  })
  const [{ filename }] = JSON.parse(result)
  const archive = join(stage, filename)
  await copyFile(archive, join(output, name + '.tgz'))
  return archive
}

try {
  await mkdir(output, { recursive: true })
  for (const client of ['react', 'vue']) {
    const name = 'flint-' + client
    await pack(name + '-components', await componentPackage(root, client, temp))
    const archive = await pack(name, sdkPackage(root, client).files)

    const lockPath = join(root, 'scaffold', client, 'package-lock.json')
    const lock = JSON.parse(await readFile(lockPath, 'utf8'))
    const packageJSON = JSON.parse(execFileSync('tar', ['-xOf', archive, 'package/package.json']))
    const dependency = lock.packages['node_modules/' + packageJSON.name]
    const integrity = createHash('sha512').update(await readFile(archive)).digest('base64')
    dependency.version = packageJSON.version
    // Replace each map in full, including peers that stopped being optional.
    for (const key of ['dependencies', 'peerDependencies', 'peerDependenciesMeta']) {
      const specs = packageJSON[key]
      if (specs) dependency[key] = Object.fromEntries(Object.keys(specs).sort().map(name => [name, specs[name]]))
      else delete dependency[key]
    }
    dependency.integrity = 'sha512-' + integrity
    await writeFile(lockPath, JSON.stringify(lock, null, 2) + '\n')
  }
} finally {
  await rm(temp, { recursive: true, force: true })
}
