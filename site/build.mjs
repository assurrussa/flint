import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const site = fileURLToPath(new URL('.', import.meta.url))
const repo = resolve(site, '..')
process.chdir(site)
const git = (...args) => execFileSync('git', args, { cwd: repo, encoding: 'utf8' }).trim()
const main = { key: 'main', title: 'Main', ref: git('rev-parse', 'HEAD') }
const releases = JSON.parse(readFileSync('versions.json', 'utf8'))
const versions = [main, ...releases].map(release => {
  if (!/^[a-z0-9][a-z0-9.-]*$/.test(release.key) || !/^[a-f0-9]{40}$/.test(release.ref)) throw new Error('Invalid documentation revision')
  return { ...release, base: '/flint/' + (release.key === 'main' ? '' : release.key + '/') }
})
if (new Set(versions.map(item => item.key)).size !== versions.length) throw new Error('Duplicate version path')
const run = (command, args, env) => execFileSync(command, args, { stdio: 'inherit', env })
const prepare = process.argv.includes('--prepare')
rmSync('.work', { force: true, recursive: true })
mkdirSync('.work')
if (!prepare) rmSync('dist', { force: true, recursive: true })

for (const { key, ref, base } of versions) {
  let root = repo
  if (key !== 'main') {
    if (prepare) break
    // Read the archived content and SDK. Run only the current build scripts.
    root = resolve('.work', key)
    mkdirSync(root)
    const archive = join(root, 'sources.tar')
    git('archive', '--output=' + archive, ref)
    run('tar', ['-xf', archive, '-C', root])
    rmSync(archive)
  }
  const env = {
    ...process.env, FLINT_MANUAL_SOURCE: root,
    FLINT_MANUAL: JSON.stringify({ versions, channel: key, ref, base }),
  }
  rmSync('.work/source', { force: true, recursive: true })
  run(process.execPath, ['stage.mjs'], env)
  // The demo is local, served with the site and built from the same revision.
  run('python3', ['-B', '../scripts/docs-ui.py', '--source', root, '--output', resolve('.work/source/public/demo')], env)
  if (prepare) break
  const out = key === 'main' ? 'dist' : 'dist/' + key
  run(resolve('node_modules/.bin/vitepress'), ['build', '.', '--outDir', resolve(out)], env)
  if (!existsSync(join(out, 'index.html'))) throw new Error('Missing built home page for ' + key)
  cpSync('.work/manifest.json', '.work/' + key + '.json')
}
