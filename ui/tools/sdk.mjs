import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'

// Hash the logical package before inserting the fingerprint itself. Pair each
// relative POSIX name with a fixed-size digest so file boundaries are unambiguous.
function fingerprint(files) {
  const digest = createHash('sha256')
  for (const name of [...files.keys()].sort()) {
    const data = files.get(name)
    const normalized = /\.(?:tsx?|mts|vue|m?js|css|json|txt)$/.test(name)
      ? data.toString('utf8').replaceAll('\r\n', '\n')
      : data
    digest.update(name).update('\0').update(createHash('sha256').update(normalized).digest())
  }
  return digest.digest('hex')
}

// The embedded build and npm pack consume exactly the same per-client inputs.
export function sdkPackage(root, client) {
  const config = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))
  const files = new Map()
  const src = join(root, 'src')
  const other = client === 'react' ? 'vue' : 'react'
  for (const folder of [client, 'shared', 'datagrid', 'form']) {
    for (const entry of readdirSync(join(src, folder), { recursive: true, withFileTypes: true })) {
      if (!entry.isFile()) continue
      const path = join(entry.parentPath, entry.name)
      const name = relative(src, path).split(sep).join('/')
      if (name === client + '/entry.ts' || name.startsWith(folder + '/' + other + '/')) continue
      if (name.split('/').some(part => part.startsWith('.') || part === 'node_modules')) continue
      files.set(name, readFileSync(path))
    }
  }
  files.set('native/session-history.js', readFileSync(join(src, 'native/session-history.js')))
  for (const name of ['build.mjs', 'build.d.mts', 'sdk.mjs', 'typecheck.mjs']) {
    files.set(name, readFileSync(join(root, 'tools', name)))
  }

  const framework = client === 'react' ? ['react', 'react-dom'] : ['vue']
  const inertia = client === 'react' ? '@inertiajs/react' : '@inertiajs/vue3'
  const plugin = '@vitejs/plugin-' + client
  const peers = Object.fromEntries([...framework, inertia].map(name => [name, config.dependencies[name]]))
  const entry = `./${client}/index.${client === 'react' ? 'tsx' : 'ts'}`
  const gridEntry = client === 'react' ? './datagrid/react/DataGrid.tsx' : './datagrid/vue/index.ts'
  const formEntry = client === 'react' ? './form/react/Form.tsx' : './form/vue/index.ts'
  files.set('index.d.ts', `/// <reference path="./shared/virtual.d.ts" />\nexport * from '${entry}'\n`)

  const version = '0.2.0'
  const packageJSON = {
    name: '@assurrussa/flint-' + client,
    version,
    flint: {
      sdkVersion: version,
      contract: 9,
      slugEditor: true,
      htmlEditor: true,
      treePicker: true,
      galleryEditor: true,
      lazyDetail: true,
      relationForms: true,
      independentSections: true,
    },
    type: 'module',
    sideEffects: ['**/*.css', './native/session-history.js'],
    types: './index.d.ts',
    exports: {
      '.': { types: './index.d.ts', import: entry },
      './datagrid': { types: gridEntry, import: gridEntry },
      './form': { types: formEntry, import: formEntry },
      './build': { types: './build.d.mts', import: './build.mjs' },
    },
    dependencies: Object.fromEntries(Object.keys(config.dependencies).sort()
      .filter(name => name === '@inertiajs/core' || name === 'tus-js-client' || name.startsWith('@tiptap/'))
      .map(name => [name, config.dependencies[name]])),
    peerDependencies: { ...peers, [plugin]: config.devDependencies[plugin], vite: config.devDependencies.vite },
  }
  const serialize = () => JSON.stringify(packageJSON, null, 2) + '\n'
  files.set('package.json', serialize())
  packageJSON.flint.sdkFingerprint = fingerprint(files)
  files.set('package.json', serialize())
  return { files, packageJSON }
}
