import { isAbsolute, resolve } from 'node:path'
import { normalizePath } from 'vite'

const fieldModule = 'virtual:flint-fields'
const fieldModuleID = '\0' + fieldModule

function customFields(client, fields) {
  const entries = Object.entries(fields).sort(([left], [right]) => left.localeCompare(right))
  let root

  return {
    name: 'flint-fields',
    configResolved(config) {
      root = config.root
    },
    resolveId(id) {
      return id === fieldModule ? fieldModuleID : undefined
    },
    load(id) {
      if (id !== fieldModuleID) return
      const imports = entries.map(([, specifier], index) => {
        const path = isAbsolute(specifier) || specifier.startsWith('.')
          ? normalizePath(resolve(root, specifier))
          : specifier
        return `import field${index} from ${JSON.stringify(path)}`
      })
      const pairs = entries.map(([key], index) => `[${JSON.stringify(key)}, field${index}]`)
      return `${imports.join('\n')}\nexport default Object.assign(Object.create(null), Object.fromEntries([${pairs.join(',')}]))`
    },
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: 'flint-manifest.json',
        source: JSON.stringify({ client, contract: 2, components: entries.map(([key]) => key) }) + '\n',
      })
    },
  }
}

export async function flintBuild(client, { entry = './app.ts', outDir = 'dist', fields = {} } = {}) {
  const framework = client === 'react' ? await import('@vitejs/plugin-react') : await import('@vitejs/plugin-vue')
  return {
    base: '/vendor/flint/',
    publicDir: false,
    plugins: [framework.default(), customFields(client, fields)],
    build: {
      outDir,
      emptyOutDir: true,
      cssCodeSplit: false,
      rolldownOptions: {
        input: entry,
        output: {
          entryFileNames: 'app.js',
          chunkFileNames: 'assets/[name]-[hash].js',
          assetFileNames: asset => asset.names.some(name => name.endsWith('.css'))
            ? 'style.css'
            : 'assets/[name]-[hash][extname]',
        },
      },
    },
  }
}
