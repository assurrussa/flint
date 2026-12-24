import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { tmpdir } from 'node:os'
import test, { type TestContext } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { sdkPackage } from './sdk.mjs'

const ui = fileURLToPath(new URL('..', import.meta.url))

function scratch(t: TestContext) {
  const root = mkdtempSync(join(tmpdir(), 'flint-sdk-identity-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  return root
}

function listFiles(dir: string): string[] {
  const out: string[] = []
  for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) out.push(join(entry.parentPath, entry.name).slice(dir.length + 1))
  }
  return out
}

test('SDK identity follows normalized package inputs independently for React and Vue', t => {
  const a = scratch(t)
  const b = scratch(t)
  const paths = [
    'tools/sdk.mjs', 'tools/build.mjs', 'tools/build.d.mts', 'tools/typecheck.mjs', 'src/native/session-history.js',
    'src/shared/slug.ts', 'src/shared/fonts/inter-OFL.txt', 'src/react/Field.tsx', 'src/vue/Field.vue', 'src/datagrid/react/Grid.tsx',
    'src/datagrid/vue/Grid.vue', 'src/form/react/Form.tsx', 'src/form/vue/Form.vue',
    'src/react/entry.ts', 'src/vue/entry.ts', 'sdk/flint-react.tgz',
  ]
  const config = JSON.parse(readFileSync(join(ui, 'package.json'), 'utf8'))
  for (const root of [a, b]) {
    writeFileSync(join(root, 'package.json'), JSON.stringify(config))
    for (const name of root === a ? paths : [...paths].reverse()) {
      mkdirSync(dirname(join(root, name)), { recursive: true })
      writeFileSync(join(root, name), root === a ? 'one\ntwo\n' : 'one\r\ntwo\r\n')
    }
  }
  const fingerprint = (root: string, client: string) => sdkPackage(root, client).packageJSON.flint.sdkFingerprint
  const react = fingerprint(a, 'react')
  const vue = fingerprint(a, 'vue')
  assert.notEqual(react, vue)
  assert.equal(fingerprint(b, 'react'), react)
  assert.equal(fingerprint(b, 'vue'), vue)
  for (const name of ['src/react/entry.ts', 'sdk/flint-react.tgz', 'src/vue/Field.vue', 'src/datagrid/vue/Grid.vue', 'src/form/vue/Form.vue']) {
    writeFileSync(join(b, name), 'changed')
  }
  assert.equal(fingerprint(b, 'react'), react)
  assert.notEqual(fingerprint(b, 'vue'), vue)
  renameSync(join(b, 'src/react/Field.tsx'), join(b, 'src/react/Input.tsx'))
  assert.notEqual(fingerprint(b, 'react'), react)
  writeFileSync(join(a, 'src/shared/slug.ts'), 'changed')
  assert.notEqual(fingerprint(a, 'react'), react)
  assert.notEqual(fingerprint(a, 'vue'), vue)
})

for (const client of ['react', 'vue'] as const) {
  test(client + ' standalone components ship compiled DataGrid, Form, and UI primitives with one peer', t => {
    const root = scratch(t)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', 'flint-' + client + '-components.tgz'), '-C', root])
    const pkgDir = join(root, 'package')
    const read = (file: string) => readFileSync(join(pkgDir, file), 'utf8')
    const pkg = JSON.parse(read('package.json'))
    assert.equal(pkg.name, '@assurrussa/flint-' + client + '-components')
    assert.deepEqual(Object.keys(pkg.peerDependencies), [client])
    assert.deepEqual(pkg.dependencies ?? {}, {})
    assert.deepEqual(pkg.optionalDependencies ?? {}, {})
    assert.deepEqual(pkg.sideEffects, ['**/*.css'])
    for (const name of ['datagrid', 'form', 'ui'] as const) {
      const entry = pkg.exports['./' + name]
      assert.ok(entry, 'missing export ./' + name)
      assert.ok(read(pkg.exports['.'].import).includes("'./" + name + ".js'"))
      const expectedSymbol = name === 'datagrid' ? 'DataGrid' : name === 'form' ? 'Form' : 'Button'
      assert.ok(read(entry.types).includes(expectedSymbol))
      const bundle = read(entry.import)
      assert.ok(bundle.startsWith("import './" + name + ".css'"))
      const expectedCSS = name === 'datagrid' ? '.datagrid-scroll' : name === 'form' ? '.flint-standalone-form' : '.flint-button'
      assert.ok(read(name + '.css').includes(expectedCSS))
      for (const [, dependency] of bundle.matchAll(/from ['"]([^'"]+)['"]/g)) {
        assert.ok(
          dependency === client || dependency.startsWith(client + '/') || dependency.startsWith('./'),
          `unexpected dependency ${dependency} in ${client}/${name}`,
        )
      }
    }
    const leaked = listFiles(pkgDir).filter(file => /\.(tsx|vue)$/.test(file))
    assert.deepEqual(leaked, [], `${client} components package must not ship raw .tsx/.vue files`)
  })

  test(client + ' compiled npm SDK ships ESM + .d.ts with SemVer peers, no raw SFC/TSX, and matches dist manifest', async t => {
    const root = scratch(t)
    symlinkSync(join(ui, 'node_modules'), join(root, 'node_modules'))
    execFileSync('tar', ['-xzf', join(ui, 'sdk', 'flint-' + client + '.tgz'), '-C', root])
    const pkgDir = join(root, 'package')
    const sdk = JSON.parse(readFileSync(join(pkgDir, 'package.json'), 'utf8'))
    assert.equal(sdk.name, '@assurrussa/flint-' + client)
    assert.equal(sdk.flint.sdkVersion, sdk.version)
    assert.match(sdk.flint.sdkFingerprint, /^[0-9a-f]{64}$/)
    assert.equal(sdk.flint.contract, 9)
    assert.equal(sdk.flint.slugEditor, true)
    assert.equal(sdk.peerDependencies.vite, '^8.0.0')
    if (client === 'react') {
      assert.equal(sdk.peerDependencies.react, '^18.2.0 || ^19.0.0')
      assert.equal(sdk.peerDependencies['react-dom'], '^18.2.0 || ^19.0.0')
    } else {
      assert.equal(sdk.peerDependencies.vue, '^3.5.0')
    }

    const packedFiles = listFiles(pkgDir)
    assert.deepEqual(packedFiles.filter(file => /\.(tsx|vue)$/.test(file)), [], 'compiled SDK must contain zero .tsx/.vue files')
    const other = client === 'react' ? 'vue/' : 'react/'
    assert.deepEqual(packedFiles.filter(file => file.startsWith(other)), [], `compiled ${client} SDK must not leak ${other}`)

    const { packageJSON } = sdkPackage(ui, client)
    assert.deepEqual(sdk.flint, packageJSON.flint)

    const embedded = JSON.parse(readFileSync(join(ui, 'dist', client, 'flint-manifest.json'), 'utf8'))
    const { flintBuild } = await import(pathToFileURL(join(pkgDir, 'build.mjs')).href)
    const config = await flintBuild(client, { pages: { Custom: './Custom' } })
    const registry = config.plugins.find((plugin: { name: string }) => plugin.name === 'flint-registry')
    registry.configResolved({ root })
    let installed!: Record<string, unknown>
    registry.generateBundle.call({ emitFile(file: { source: string }) { installed = JSON.parse(file.source) } })
    assert.ok((installed.pages as string[]).includes('Custom'))
    assert.ok(!(installed.pages as string[]).includes('Flint/UIGallery'), 'UIGallery must be opt-in for custom clients')
    for (const [key, value] of Object.entries(sdk.flint)) {
      assert.equal(embedded[key], value, key)
      assert.equal(installed[key], value, key)
    }

    // Scaffold package.json references published npm package and includes Vite HMR dev script.
    const scaffold = JSON.parse(readFileSync(join(ui, 'scaffold', client, 'package.json'), 'utf8'))
    assert.equal(scaffold.scripts.dev, 'vite')
    assert.ok(!String(scaffold.dependencies[sdk.name]).startsWith('file:'), 'scaffold must reference npm SemVer, not file:.tgz')
  })
}
