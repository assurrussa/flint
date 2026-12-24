import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { isAbsolute, join, relative, sep } from 'node:path'

export function sdkVersion(root) {
  const override = process.env.FLINT_SDK_VERSION?.trim().replace(/^v/, '')
  if (override) return override
  const config = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'))
  return config.version || '1.0.0'
}

function caretRange(spec) {
  if (!spec || /^[~^<>=\s*]/.test(spec)) return spec
  return '^' + spec
}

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

// The embedded build and npm pack consume the exact same normalized source inputs
// to derive a deterministic SDK fingerprint and package metadata.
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

  const peers = client === 'react'
    ? {
        '@inertiajs/react': '^3.0.0',
        '@vitejs/plugin-react': '^6.0.0',
        react: '^18.2.0 || ^19.0.0',
        'react-dom': '^18.2.0 || ^19.0.0',
        vite: '^8.0.0',
      }
    : {
        '@inertiajs/vue3': '^3.0.0',
        '@vitejs/plugin-vue': '^6.0.0',
        vite: '^8.0.0',
        vue: '^3.5.0',
      }

  const entryJS = `./${client}/index.js`
  const entryTypes = './index.d.ts'
  const gridEntry = client === 'react' ? './datagrid/react/DataGrid' : './datagrid/vue/index'
  const formEntry = client === 'react' ? './form/react/Form' : './form/vue/index'
  files.set('index.d.ts', `/// <reference path="./shared/virtual.d.ts" />\nexport * from '${entryJS}'\n`)

  const version = sdkVersion(root)
  const packageJSON = {
    name: '@assurrussa/flint-' + client,
    version,
    description: `Flint ${client === 'react' ? 'React' : 'Vue'} admin panel SDK, Inertia shell, and Vite build plugin for Laravel Go.`,
    license: 'MIT',
    repository: { type: 'git', url: 'https://github.com/assurrussa/flint.git', directory: 'ui' },
    homepage: 'https://assurrussa.github.io/flint/docs/sdk',
    publishConfig: { access: 'public' },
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
      actionEffects: true,
      tableSummaries: true,
      softDeleteModes: true,
      morphToSelect: true,
      fullPageView: true,
      richTextLinks: true,
    },
    type: 'module',
    sideEffects: ['**/*.css', './native/session-history.js'],
    types: entryTypes,
    exports: {
      '.': { types: entryTypes, import: entryJS },
      './controllers': { types: `./${client}/controllers.d.ts`, import: `./${client}/controllers.js` },
      './datagrid': { types: gridEntry + '.d.ts', import: gridEntry + '.js' },
      './form': { types: formEntry + '.d.ts', import: formEntry + '.js' },
      './build': { types: './build.d.mts', import: './build.mjs' },
    },
    dependencies: Object.fromEntries(Object.keys(config.dependencies).sort()
      .filter(name => name === '@inertiajs/core' || name === 'tus-js-client' || name.startsWith('@tiptap/'))
      .map(name => [name, caretRange(config.dependencies[name])])),
    peerDependencies: peers,
  }
  const serialize = () => JSON.stringify(packageJSON, null, 2) + '\n'
  files.set('package.json', serialize())
  packageJSON.flint.sdkFingerprint = fingerprint(files)
  files.set('package.json', serialize())
  return { files, packageJSON }
}

function sdkReadme(pkgName, client) {
  const framework = client === 'react' ? 'React' : 'Vue'
  return `# ${pkgName}

Compiled ESM + TypeScript SDK and Vite plugin for building custom [Flint](https://github.com/assurrussa/flint) ${framework} admin panels on Laravel Go.

## Exports

- \`${pkgName}\` — \`mountFlint\`, \`Shell\`, UI primitives, hooks/composables, and contracts
- \`${pkgName}/controllers\` — framework-free controller factories, write-engine primitives, and pure helpers
- \`${pkgName}/build\` — \`flintBuild('${client}', { ... })\` Vite plugin with HMR and auto-discovery
- \`${pkgName}/datagrid\` — standalone DataGrid renderer and layout helpers
- \`${pkgName}/form\` — standalone Form and Wizard renderer

## License

MIT
`
}

// Compile the per-client SDK into publishable ESM (.js) + .d.ts + CSS + fonts,
// keeping virtual:flint-* imports external so flintBuild() resolves them per host.
export async function buildSdkPackage(root, client, temp) {
  const { default: react } = await import('@vitejs/plugin-react')
  const { default: vue } = await import('@vitejs/plugin-vue')
  const { build } = await import('vite')
  const { files: sourceFiles, packageJSON } = sdkPackage(root, client)
  const src = join(root, 'src')
  const out = new Map()

  // 1. Copy static non-TS/non-Vue assets (CSS, fonts, native JS, tools, virtual.d.ts).
  for (const [name, data] of sourceFiles) {
    if (name.endsWith('.css') || name.startsWith('shared/fonts/') || name.startsWith('native/')
      || name === 'shared/virtual.d.ts' || !name.includes('/')) {
      out.set(name, data)
    }
  }

  // 2. Collect every client module entry so lazy pages, slots, boot, and locale chunks compile cleanly.
  const entries = {}
  for (const name of sourceFiles.keys()) {
    if (!name.includes('/') || name.endsWith('.d.ts') || name.endsWith('.css')
      || name.startsWith('shared/fonts/') || name.startsWith('native/')) {
      continue
    }
    if (name.startsWith('shared/examples/')) continue
    if (/\.(?:tsx?|vue|js)$/.test(name)) {
      const key = name.replace(/\.(?:tsx?|vue|js)$/, '')
      entries[key] = join(src, name)
    }
  }

  // 3. Compile ESM modules while preserving module layout and externalizing peers, CSS, and virtual modules.
  const [{ output }] = await build({
    root,
    configFile: false,
    publicDir: false,
    envDir: false,
    logLevel: 'warn',
    plugins: [client === 'react' ? react() : vue()],
    build: {
      write: false,
      target: 'es2022',
      minify: false,
      cssMinify: false,
      lib: { entry: entries, formats: ['es'] },
      rolldownOptions: {
        external: (id, importer) => {
          if (id.startsWith('virtual:flint-') || id.endsWith('.css')) return true
          if (!id.startsWith('.') && !isAbsolute(id)) return true
          if (importer && id.includes('/native/')) return true
          return false
        },
        output: {
          preserveModules: true,
          preserveModulesRoot: src,
          entryFileNames: chunk => chunk.name.replace(/\.vue$/, '') + '.js',
          chunkFileNames: 'chunks/[name]-[hash].js',
        },
      },
    },
  })

  for (const item of output) {
    if (item.type === 'chunk') {
      // Rewrite any leftover .vue.js imports to .js if plugin-vue emitted a split virtual suffix.
      out.set(item.fileName, item.code)
    } else {
      out.set(item.fileName, item.source)
    }
  }

  // 4. Emit strict TypeScript declarations (.d.ts) for all public entries.
  const declRoot = join(temp, 'sdk-types-' + client)
  const publicSources = [
    join(src, 'shared/virtual.d.ts'),
    join(src, client === 'react' ? 'react/index.tsx' : 'vue/index.ts'),
    join(src, client + '/controllers.ts'),
    join(src, client === 'react' ? 'datagrid/react/DataGrid.tsx' : 'datagrid/vue/index.ts'),
    join(src, client === 'react' ? 'form/react/Form.tsx' : 'form/vue/index.ts'),
  ]
  const compiler = client === 'react' ? 'typescript/bin/tsc' : 'vue-tsc/bin/vue-tsc.js'
  execFileSync(process.execPath, [
    join(root, 'node_modules', compiler), '--strict', '--declaration', '--emitDeclarationOnly',
    '--rootDir', 'src', '--outDir', declRoot, '--target', 'ES2022', '--module', 'ESNext',
    '--moduleResolution', 'bundler', '--jsx', 'react-jsx', '--lib', 'ES2022,DOM,DOM.Iterable',
    '--skipLibCheck', '--allowImportingTsExtensions', '--types', 'vite/client', ...publicSources,
  ], { cwd: root, stdio: 'inherit' })
  for (const entry of readdirSync(declRoot, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue
    const full = join(entry.parentPath, entry.name)
    const name = relative(declRoot, full).split(sep).join('/').replace(/\.vue\.d\.ts$/, '.d.ts')
    const text = readFileSync(full, 'utf8')
      .replace(/^import ['"][^'"]+\.css['"];\r?\n/gm, '')
      .replace(/(['"]\.{1,2}\/[^'"]+)\.(tsx?|vue)(?=['"])/g, '$1.js')
      .replace(/(import\("vue"\)\.ComponentProvideOptions, false, \{\}), any>/g, '$1>')
    out.set(name, text)
  }

  // 5. Add LICENSE, README, and final package.json.
  const licensePath = join(root, '../LICENSE')
  if (existsSync(licensePath)) out.set('LICENSE', readFileSync(licensePath))
  out.set('README.md', sdkReadme(packageJSON.name, client))
  out.set('package.json', JSON.stringify(packageJSON, null, 2) + '\n')

  return { files: out, packageJSON }
}
