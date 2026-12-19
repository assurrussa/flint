import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test, { type TestContext } from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { sdkPackage } from './sdk.mjs'

const ui = fileURLToPath(new URL('..', import.meta.url))

function scratch(t: TestContext) {
  const root = mkdtempSync(join(tmpdir(), 'flint-sdk-identity-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  return root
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

for (const client of ['react', 'vue']) {
  test(client + ' standalone controls ship compiled modules and declarations with one peer', t => {
    const root = scratch(t)
    execFileSync('tar', ['-xzf', join(ui, 'sdk', 'flint-' + client + '-components.tgz'), '-C', root])
    const read = (file: string) => readFileSync(join(root, 'package', file), 'utf8')
    const pkg = JSON.parse(read('package.json'))
    assert.equal(pkg.name, '@assurrussa/flint-' + client + '-components')
    assert.deepEqual(Object.keys(pkg.peerDependencies), [client])
    assert.deepEqual(pkg.dependencies ?? {}, {})
    assert.deepEqual(pkg.optionalDependencies ?? {}, {})
    assert.deepEqual(pkg.sideEffects, ['**/*.css'])
    for (const name of ['datagrid', 'form']) {
      const entry = pkg.exports['./' + name]
      assert.ok(read(pkg.exports['.'].import).includes("'./" + name + ".js'"))
      assert.ok(read(entry.types).includes(name === 'datagrid' ? 'DataGrid' : 'Form'))
      const bundle = read(entry.import)
      assert.ok(bundle.startsWith("import './" + name + ".css'"))
      assert.ok(read(name + '.css').includes(name === 'datagrid' ? '.datagrid-scroll' : '.flint-standalone-form'))
      for (const [, dependency] of bundle.matchAll(/from ['"]([^'"]+)['"]/g)) {
        assert.ok(dependency === client || dependency.startsWith(client + '/'), dependency)
      }
    }
  })

  test(client + ' scaffold locks the packed SDK and all its dependency declarations', () => {
    const archive = join(ui, 'sdk', 'flint-' + client + '.tgz')
    const sdk = JSON.parse(execFileSync('tar', ['-xOf', archive, 'package/package.json'], { encoding: 'utf8' }))
    const lock = JSON.parse(readFileSync(join(ui, 'scaffold', client, 'package-lock.json'), 'utf8'))
    const entry = lock.packages['node_modules/' + sdk.name]
    assert.equal(entry.resolved, 'file:flint-sdk.tgz')
    assert.equal(entry.integrity, 'sha512-' + createHash('sha512').update(readFileSync(archive)).digest('base64'))
    assert.equal(entry.version, sdk.version)
    for (const key of ['dependencies', 'peerDependencies', 'peerDependenciesMeta']) {
      assert.deepEqual(entry[key] ?? {}, sdk[key] ?? {}, key)
    }
    const { dependencies } = JSON.parse(readFileSync(join(ui, 'package.json'), 'utf8'))
    assert.ok(dependencies['@inertiajs/core'])
    assert.equal(sdk.dependencies['@inertiajs/core'], dependencies['@inertiajs/core'])
  })

  test(client + ' embedded and installed builds report the same SDK and Slug capability', async t => {
    const root = scratch(t)
    symlinkSync(join(ui, 'node_modules'), join(root, 'node_modules'))
    execFileSync('tar', ['-xzf', join(ui, 'sdk', 'flint-' + client + '.tgz'), '-C', root])
    const pkg = join(root, 'package')
    const sdk = JSON.parse(readFileSync(join(pkg, 'package.json'), 'utf8'))
    assert.equal(sdk.flint.sdkVersion, sdk.version)
    assert.match(sdk.flint.sdkFingerprint, /^[0-9a-f]{64}$/)
    assert.equal(sdk.flint.contract, 9)
    assert.equal(sdk.flint.slugEditor, true)
    const { packageJSON, files } = sdkPackage(ui, client)
    assert.deepEqual(sdk.flint, packageJSON.flint)
    for (const [name, data] of files) {
      assert.deepEqual(readFileSync(join(pkg, name)), Buffer.from(data), name)
    }
    const embedded = JSON.parse(readFileSync(join(ui, 'dist', client, 'flint-manifest.json'), 'utf8'))
    const { flintBuild } = await import(pathToFileURL(join(pkg, 'build.mjs')).href)
    const config = await flintBuild(client, { pages: { Custom: './Custom' } })
    const registry = config.plugins.find((plugin: { name: string }) => plugin.name === 'flint-registry')
    registry.configResolved({ root })
    let installed!: Record<string, unknown>
    registry.generateBundle.call({ emitFile(file: { source: string }) { installed = JSON.parse(file.source) } })
    assert.ok((installed.pages as string[]).includes('Custom'))
    for (const [key, value] of Object.entries(sdk.flint)) {
      assert.equal(embedded[key], value, key)
      assert.equal(installed[key], value, key)
    }
  })
}
