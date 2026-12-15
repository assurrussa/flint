import { existsSync } from 'node:fs'
import { isAbsolute, resolve } from 'node:path'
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

function flintRegistry(client, options) {
  const registries = {
    fields: registry({}, options.fields),
    pages: registry(builtins(client, 'pages', pages), options.pages),
    slots: registry(builtins(client, 'slots', slots), options.slots),
  }
  const prefix = '\0virtual:flint-'
  let root

  return {
    name: 'flint-registry',
    configResolved(config) {
      root = config.root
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
      return `${imports.join('\n')}\nexport default Object.assign(Object.create(null), Object.fromEntries([${pairs.join(',')}]))`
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
