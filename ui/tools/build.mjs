import { existsSync, readdirSync } from 'node:fs'
import { isAbsolute, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { normalizePath } from 'vite'

const pages = {
  'Flint/AuditLog': 'AuditLogPage',
  'Flint/Access': 'AccessPage',
  'Flint/Access/Administrators': 'AdministratorsPage',
  'Flint/Access/AdministratorGrid': 'AdministratorGridPage',
  'Flint/Root': 'RootPage',
  'Flint/Error': 'ErrorPage',
  'Flint/Guest': 'GuestPage',
  'Flint/Info': 'InfoPage',
  'Flint/Dashboard': 'DashboardPage',
  'Flint/UIGallery': 'GalleryPage',
  'Flint/Monitor/QueueJobs': 'MonitorPage',
  'Flint/Monitor/Queues': 'MonitorPage',
  'Flint/Operations': 'OperationsPage',
  'Flint/Notifications': 'NotificationsPage',
  'Flint/Monitor/Workflows': 'MonitorPage',
  'Flint/Resources/Form': 'FormPage',
  'Flint/Resources/Index': 'IndexPage',
  'Flint/Settings/Appearance': 'AppearancePage',
  'Flint/Settings/Index': 'SettingsPage',
  'Flint/Settings/AdminInvitations': 'InvitationSettingsPage',
  'Flint/Settings/MCPClients': 'MCPClientsPage',
  'Flint/Settings/MCPKeys': 'MCPKeysPage',
  'Flint/MCP/Proposals': 'MCPProposalsPage',
  'Flint/Settings/Notifications': 'NotificationPreferencesPage',
  'Flint/Settings/Profile': 'ProfilePage',
  'Flint/Settings/Security': 'SecurityPage',
}

const slots = {
  'flint.operations': 'OperationIndicator',
  'flint.inbox': 'NotificationBellSlot',
  'flint.search': 'Search',
  'flint.locale': 'LocaleControl',
  'flint.theme': 'ThemeControl',
  'flint.profile': 'Account',
  'flint.sidebar': 'Sidebar',
  'flint.breadcrumbs': 'Breadcrumbs',
  'flint.version': 'Version',
  'flint.settings.appearance': 'AppearanceSetting',
  'flint.settings.locale': 'LocaleSetting',
  'flint.settings.theme': 'ThemeSetting',
  'flint.settings.display': 'DisplaySetting',
}

function builtins(client, kind, names) {
  const source = new URL('../src/', import.meta.url)
  const base = existsSync(fileURLToPath(source)) ? source : new URL('./', import.meta.url)
  const path = normalizePath(fileURLToPath(new URL(client + '/' + kind + '.ts', base)))
  return Object.fromEntries(Object.entries(names).map(([key, name]) => [key, { path, name }]))
}

function registry(defaults, overrides) {
  return Object.entries({ ...defaults, ...overrides })
    .filter(([, component]) => component !== false)
    .sort(([left], [right]) => left.localeCompare(right))
}

function discoverPages(directory, extension, overrides) {
  const files = Object.create(null)
  function visit(folder, prefix) {
    for (const entry of readdirSync(folder, { withFileTypes: true })) {
      if (entry.name.startsWith('.')) continue
      const path = join(folder, entry.name)
      if (entry.isDirectory()) visit(path, prefix + entry.name + '/')
      if (!entry.isFile() || !entry.name.endsWith(extension)) continue
      const name = prefix + entry.name.slice(0, -extension.length)
      if (name.startsWith('Flint/')) throw new Error('Reserved Flint page name: ' + name)
      if (!Object.hasOwn(overrides, name)) files[name] = path
    }
  }
  if (existsSync(directory)) visit(directory, '')
  return files
}

function flintRegistry(client, options) {
  const registries = {
    fields: registry({}, options.fields),
    pages: registry(builtins(client, 'pages', pages), options.pages),
    slots: registry(builtins(client, 'slots', slots), options.slots),
  }
  const prefix = '\0virtual:flint-'
  let root
  let automatic = []

  return {
    name: 'flint-registry',
    configResolved(config) {
      root = config.root
      if (options.pagesDir) {
        const directory = resolve(root, options.pagesDir)
        const files = discoverPages(directory, client === 'react' ? '.tsx' : '.vue', options.pages ?? {})
        automatic = Object.keys(files).sort()
        registries.pages = registry(Object.fromEntries(registries.pages), files)
      }
    },
    resolveId(id) {
      const key = id.replace(/^virtual:flint-/, '')
      if (key !== id && Object.hasOwn(registries, key)) return prefix + key
    },
    load(id) {
      if (!id.startsWith(prefix)) return
      const entries = registries[id.slice(prefix.length)]
      if (!entries) return
      const imports = entries.map(([, component], index) => {
        if (typeof component !== 'string') {
          return `import { ${component.name} as entry${index} } from ${JSON.stringify(component.path)}`
        }
        const path = isAbsolute(component) || component.startsWith('.')
          ? normalizePath(resolve(root, component))
          : component
        return `import entry${index} from ${JSON.stringify(path)}`
      })
      const pairs = entries.map(([key], index) => `[${JSON.stringify(key)}, entry${index}]`)
      const names = entries === registries.pages ? `export const automaticPages = ${JSON.stringify(automatic)}\n` : ''
      return `${imports.join('\n')}\n${names}export default Object.assign(Object.create(null), Object.fromEntries([${pairs.join(',')}]))`
    },
    generateBundle() {
      const keys = entries => entries.map(([key]) => key)
      this.emitFile({
        type: 'asset',
        fileName: 'flint-manifest.json',
        source: JSON.stringify({
          client,
          contract: 9,
          htmlEditor: true,
          relationForms: true,
          independentSections: true,
          components: keys(registries.fields),
          pages: keys(registries.pages),
          slots: keys(registries.slots),
        }) + '\n',
      })
    },
  }
}

export async function flintBuild(client, { entry = './app.ts', outDir = 'dist', ...options } = {}) {
  const framework = client === 'react' ? await import('@vitejs/plugin-react') : await import('@vitejs/plugin-vue')
  return {
    base: '/vendor/flint/',
    publicDir: false,
    plugins: [framework.default(), flintRegistry(client, options)],
    build: {
      outDir,
      emptyOutDir: true,
      license: { fileName: "third-party-notices.md" },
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
