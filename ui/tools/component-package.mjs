import { execFileSync } from 'node:child_process'
import { readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import react from '@vitejs/plugin-react'
import vue from '@vitejs/plugin-vue'
import { build } from 'vite'
import { sdkVersion } from './sdk.mjs'

const layerHeader = '@layer theme,base,datagrid,flint.tokens,flint.base,flint.layout,flint.components,flint.utilities,components,utilities;'
const existingLayer = /@layer\s+(?:theme\s*,\s*base\s*,\s*)?datagrid\s*,\s*flint\.tokens\s*,\s*flint\.base\s*,\s*flint\.layout\s*,\s*flint\.components\s*,\s*flint\.utilities(?:\s*,\s*components\s*,\s*utilities)?\s*;/g

// Reuse the public subpaths of the panel SDK. Consumers need only the
// framework runtime and ordinary CSS imports, even for the Vue components.
export async function componentPackage(root, client, temp) {
  const entries = client === 'react'
    ? { datagrid: 'datagrid/react/DataGrid.tsx', form: 'form/react/Form.tsx', ui: 'react/ui.ts' }
    : { datagrid: 'datagrid/vue/index.ts', form: 'form/vue/index.ts', ui: 'vue/ui.ts' }
  const version = sdkVersion(root)
  const files = new Map()
  const pkg = {
    name: '@assurrussa/flint-' + client + '-components',
    version,
    description: `Standalone ${client === 'react' ? 'React' : 'Vue'} DataGrid, Form, and UI primitives from Flint (no Inertia required).`,
    license: 'MIT',
    repository: { type: 'git', url: 'https://github.com/assurrussa/flint.git', directory: 'ui' },
    homepage: 'https://assurrussa.github.io/flint/docs/components',
    publishConfig: { access: 'public' },
    type: 'module',
    sideEffects: ['**/*.css'],
    types: './index.d.ts',
    exports: { '.': { types: './index.d.ts', import: './index.js' } },
    peerDependencies: client === 'react' ? { react: '^18.2.0 || ^19.0.0' } : { vue: '^3.5.0' },
  }

  const sources = Object.values(entries).map(entry => join(root, 'src', entry))
  const types = join(temp, client + '-types')
  declarations(root, client, sources, types, files)

  let index = ''
  let typeIndex = ''
  for (const [name, entry] of Object.entries(entries)) {
    const entryType = entry.replace(/\.tsx?$/, '')
    pkg.exports['./' + name] = { types: './' + entryType + '.d.ts', import: './' + name + '.js' }
    index += "export * from './" + name + ".js'\n"
    typeIndex += "export * from './" + entryType + ".js'\n"
    await bundle(root, client, name, entry, files)
  }
  const formTypeEntry = entries.form.replace(/\.tsx?$/, '')
  const uiTypeEntry = entries.ui.replace(/\.tsx?$/, '')
  index += "export { FormField as UIFormField } from './ui.js'\n"
  typeIndex += `export type { FormField } from './${formTypeEntry}.js'\n`
  typeIndex += `export { FormField as UIFormField } from './${uiTypeEntry}.js'\n`

  files.set('index.js', index)
  files.set('index.d.ts', typeIndex)
  files.set('package.json', JSON.stringify(pkg, null, 2) + '\n')
  files.set('LICENSE', readFileSync(join(root, '../LICENSE')))
  files.set('README.md', componentReadme(pkg.name, client))
  return files
}

function componentReadme(pkgName, client) {
  const framework = client === 'react' ? 'React' : 'Vue'
  return `# ${pkgName}

Standalone ${framework} components extracted from [Flint](https://github.com/assurrussa/flint) with zero Inertia runtime dependencies.

## Subpaths

- \`${pkgName}\` — re-exports DataGrid, Form, and UI primitives
- \`${pkgName}/datagrid\` — \`DataGrid\`, \`GridLayoutEditor\`, layout helpers and types
- \`${pkgName}/form\` — \`Form\`, \`Wizard\`, form state helpers and types
- \`${pkgName}/ui\` — \`Alert\`, \`Badge\`, \`Button\`, \`Card\`, \`Chart\`, \`Checkbox\`, \`ChoicePicker\`, \`Columns\`, \`DescriptionList\`, \`Drawer\`, \`DropdownMenu\`, \`EmptyState\`, \`FormField\`, \`Icon\`, \`IconButton\`, \`Input\`, \`MetricCard\`, \`Modal\`, \`Panel\`, \`Popover\`, \`Rating\`, \`Select\`, \`Skeleton\`, \`Stack\`, \`Tabs\`, \`Tooltip\`, \`TreePicker\`

## License

MIT
`
}

function declarations(root, client, sources, out, files) {
  const compiler = client === 'react' ? 'typescript/bin/tsc' : 'vue-tsc/bin/vue-tsc.js'
  execFileSync(process.execPath, [
    join(root, 'node_modules', compiler), '--strict', '--declaration', '--emitDeclarationOnly',
    '--rootDir', 'src', '--outDir', out, '--target', 'ES2022', '--module', 'ESNext',
    '--moduleResolution', 'bundler', '--jsx', 'react-jsx', '--lib', 'ES2022,DOM,DOM.Iterable',
    '--skipLibCheck', '--allowImportingTsExtensions', '--types', 'vite/client', ...sources,
  ], { cwd: root, stdio: 'inherit' })
  for (const file of readdirSync(out, { recursive: true, withFileTypes: true })) {
    if (!file.isFile()) continue
    const path = join(file.parentPath, file.name)
    const name = relative(out, path).split(sep).join('/').replace(/\.vue\.d\.ts$/, '.d.ts')
    // tsc preserves source specifiers, even when emitting declarations only.
    // Use .js for NodeNext resolution. The bundled ESM entry imports the CSS.
    const data = readFileSync(path, 'utf8')
      .replace(/^import ['"][^'"]+\.css['"];\r?\n/gm, '')
      .replace(/(['"]\.{1,2}\/[^'"]+)\.(tsx?|vue)(?=['"])/g, '$1.js')
      // Earlier Vue 3.5 releases have 19 DefineComponent parameters. Leave
      // the optional 20th (TypeEl = any) at its default when it is unused.
      .replace(/(import\("vue"\)\.ComponentProvideOptions, false, \{\}), any>/g, '$1>')
    files.set(name, data)
  }
}

async function bundle(root, client, name, entry, files) {
  const [{ output }] = await build({
    root, configFile: false, publicDir: false, envDir: false, logLevel: 'warn',
    plugins: [client === 'react' ? react() : vue()],
    build: {
      write: false, target: 'es2022', minify: false, cssMinify: false,
      lib: { entry: join(root, 'src', entry), formats: ['es'], fileName: name, cssFileName: name },
      rolldownOptions: {
        external: id => id === client || id.startsWith(client + '/'),
        output: {
          chunkFileNames: 'chunks/[name]-[hash].js',
        },
      },
    },
  })
  const code = output.find(file => file.type === 'chunk' && file.isEntry)
  const css = output.find(file => file.type === 'asset' && file.fileName === name + '.css')
  if (!code || !css) throw new Error('Unexpected bundle for ' + client + '/' + name)
  files.set(name + '.js', "import './" + name + ".css'\n" + code.code)
  const cssText = typeof css.source === 'string' ? css.source : Buffer.from(css.source).toString('utf8')
  files.set(name + '.css', layerHeader + cssText.replace(existingLayer, ''))
  for (const item of output) {
    if (item === code || item === css) continue
    files.set(item.fileName, item.type === 'chunk' ? item.code : item.source)
  }
}
