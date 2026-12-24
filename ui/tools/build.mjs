import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, isAbsolute, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { normalizePath } from 'vite'
import { sdkPackage } from './sdk.mjs'

const pages = {
  'Flint/ModelFields': { react: ['ModelFieldsPage.tsx', 'ModelFieldsPage'], vue: ['ModelFieldsPage.vue', 'default'] },
  'Flint/Analytics': { react: ['AnalyticsPage.tsx', 'AnalyticsPage'], vue: ['AnalyticsPage.vue', 'default'] },
  'Flint/AuditLog': { react: ['AuditLogPage.tsx', 'AuditLogPage'], vue: ['AuditLogPage.vue', 'default'] },
  'Flint/Access': { react: ['AccessPage.tsx', 'AccessPage'], vue: ['AccessPage.vue', 'default'] },
  'Flint/Access/Administrators': { react: ['AdministratorsPage.tsx', 'AdministratorsPage'], vue: ['AdministratorsPage.vue', 'default'] },
  'Flint/Access/AdministratorGrid': { react: ['IndexPage.tsx', 'IndexPage'], vue: ['IndexPage.vue', 'default'] },
  'Flint/Root': { react: ['Shell.tsx', 'RootPage'], vue: ['RootPage.vue', 'default'] },
  'Flint/Error': { react: ['Shell.tsx', 'ErrorPage'], vue: ['ErrorPage.vue', 'default'] },
  'Flint/Guest': { react: ['GuestPage.tsx', 'GuestPage'], vue: ['GuestPage.vue', 'default'] },
  'Flint/Info': { react: ['InfoPage.tsx', 'InfoPage'], vue: ['InfoPage.vue', 'default'] },
  'Flint/Form': { react: ['StandaloneFormPage.tsx', 'StandaloneFormPage'], vue: ['StandaloneFormPage.vue', 'default'] },
  'Flint/Grid': { react: ['StandaloneGridPage.tsx', 'StandaloneGridPage'], vue: ['StandaloneGridPage.vue', 'default'] },
  'Flint/Dashboard': { react: ['DashboardPage.tsx', 'DashboardPage'], vue: ['DashboardPage.vue', 'default'] },
  'Flint/UIGallery': { react: ['GalleryPage.tsx', 'GalleryPage'], vue: ['GalleryPage.vue', 'default'] },
  'Flint/Monitor/QueueJobs': { react: ['MonitorPage.tsx', 'MonitorPage'], vue: ['MonitorPage.vue', 'default'] },
  'Flint/Monitor/Queues': { react: ['MonitorPage.tsx', 'MonitorPage'], vue: ['MonitorPage.vue', 'default'] },
  'Flint/Operations': { react: ['OperationsPage.tsx', 'OperationsPage'], vue: ['OperationsPage.vue', 'default'] },
  'Flint/Notifications': { react: ['NotificationsPage.tsx', 'NotificationsPage'], vue: ['NotificationsPage.vue', 'default'] },
  'Flint/Monitor/Workflows': { react: ['MonitorPage.tsx', 'MonitorPage'], vue: ['MonitorPage.vue', 'default'] },
  'Flint/Resources/Form': { react: ['FormPage.tsx', 'FormPage'], vue: ['FormPage.vue', 'default'] },
  'Flint/Resources/Index': { react: ['IndexPage.tsx', 'IndexPage'], vue: ['IndexPage.vue', 'default'] },
  'Flint/Resources/Show': { react: ['ShowPage.tsx', 'ShowPage'], vue: ['ShowPage.vue', 'default'] },
  'Flint/Settings/Appearance': { react: ['AppearancePage.tsx', 'AppearancePage'], vue: ['AppearancePage.vue', 'default'] },
  'Flint/Settings/Index': { react: ['SettingsPage.tsx', 'SettingsPage'], vue: ['SettingsPage.vue', 'default'] },
  'Flint/Settings/AdminInvitations': { react: ['InvitationSettingsPage.tsx', 'InvitationSettingsPage'], vue: ['InvitationSettingsPage.vue', 'default'] },
  'Flint/Settings/MCPClients': { react: ['MCPClientsPage.tsx', 'MCPClientsPage'], vue: ['MCPClientsPage.vue', 'default'] },
  'Flint/Settings/MCPKeys': { react: ['MCPKeysPage.tsx', 'MCPKeysPage'], vue: ['MCPKeysPage.vue', 'default'] },
  'Flint/MCP/Proposals': { react: ['MCPProposalsPage.tsx', 'MCPProposalsPage'], vue: ['MCPProposalsPage.vue', 'default'] },
  'Flint/Settings/Notifications': { react: ['NotificationPreferencesPage.tsx', 'NotificationPreferencesPage'], vue: ['NotificationPreferencesPage.vue', 'default'] },
  'Flint/Settings/Profile': { react: ['ProfilePage.tsx', 'ProfilePage'], vue: ['ProfilePage.vue', 'default'] },
  'Flint/Settings/Security': { react: ['SecurityPage.tsx', 'SecurityPage'], vue: ['SecurityPage.vue', 'default'] },
  'Flint/StaffProfiles': { react: ['StaffProfilesPage.tsx', 'StaffProfilesPage'], vue: ['StaffProfilesPage.vue', 'default'] },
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

const packageFile = new URL('./package.json', import.meta.url)
const installed = existsSync(packageFile)
const source = new URL(installed ? './' : '../src/', import.meta.url)

function compiledFile(file) {
  return installed ? file.replace(/\.(?:tsx?|vue)$/, '.js') : file
}

function sdkMetadata(client) {
  if (!installed) return sdkPackage(fileURLToPath(new URL('../', import.meta.url)), client).packageJSON.flint
  const sdk = JSON.parse(readFileSync(packageFile, 'utf8'))
  if (sdk.name !== '@assurrussa/flint-' + client) throw new Error('Unexpected Flint SDK for ' + client)
  return sdk.flint
}

function builtinPages(client, options = {}) {
  const entries = Object.entries(pages).filter(([key]) =>
    key !== 'Flint/UIGallery' || !installed || options.gallery === true,
  )
  return Object.fromEntries(entries.map(([key, targets]) => {
    const [file, name] = targets[client]
    const path = normalizePath(fileURLToPath(new URL(`${client}/${compiledFile(file)}`, source)))
    return [key, { path, name }]
  }))
}

function builtins(client, kind, names) {
  const path = normalizePath(fileURLToPath(new URL(`${client}/${compiledFile(kind + '.ts')}`, source)))
  return Object.fromEntries(Object.entries(names).map(([key, name]) => [key, { path, name }]))
}

function registry(defaults, overrides) {
  return Object.entries({ ...defaults, ...overrides })
    .filter(([, component]) => component !== false)
    .sort(([left], [right]) => left.localeCompare(right))
}

function toKebabSegment(raw) {
  return raw
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1-$2')
    .replace(/[_\s]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .toLowerCase()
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

function discoverNamed(directory, extension, namespace, suffix, overrides) {
  const files = Object.create(null)
  function visit(folder, segments) {
    for (const entry of readdirSync(folder, { withFileTypes: true })) {
      if (entry.name.startsWith('.')) continue
      const path = join(folder, entry.name)
      if (entry.isDirectory()) {
        const seg = toKebabSegment(entry.name)
        if (seg) visit(path, [...segments, seg])
        continue
      }
      if (!entry.isFile() || !entry.name.endsWith(extension)) continue
      let stem = entry.name.slice(0, -extension.length)
      if (suffix && stem.length > suffix.length && stem.endsWith(suffix)) {
        stem = stem.slice(0, -suffix.length)
      }
      const key = toKebabSegment(stem)
      if (!key) continue
      const id = [namespace, ...segments, key].join('.')
      if (!Object.hasOwn(overrides, id)) files[id] = path
    }
  }
  if (existsSync(directory)) visit(directory, [])
  return files
}

function resolveMessages(extensions, overrides, owners) {
  const catalogs = Object.create(null)
  const sources = Object.create(null)
  function add(messages, owner) {
    for (const [tag, entries] of Object.entries(messages ?? {})) {
      if (tag.length > 32 || !/^[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8}){0,3}$/.test(tag)) {
        throw new Error(`Invalid Flint locale "${tag}" in ${owner}`)
      }
      const locale = tag.toLowerCase()
      const catalog = catalogs[locale] ??= Object.create(null)
      for (const [key, text] of Object.entries(entries)) {
        if (!/^[\w-]+(?:\.[\w-]+)+$/.test(key) || /^(error|recordCount)\./.test(key) || typeof text !== 'string') {
          throw new Error(`Invalid Flint message "${key}" in ${owner}. Use a namespaced key and string value.`)
        }
        const id = locale + ':' + key
        const prior = sources[id]
        if (owner === 'application' && !prior) throw new Error(`Unknown Flint message override "${id}"`)
        if (prior && (owner !== 'application' || prior === owner)) {
          throw new Error(`Flint message "${id}" conflict: ${prior} and ${owner}`)
        }
        catalog[key] = text
        sources[id] = owner
      }
    }
  }
  for (const extension of extensions) add(extension.messages, extension.id)
  add(overrides?.messages, 'application')
  if (Object.keys(sources).length) owners.messages = sources
  return catalogs
}

function resolveRegistries(client, options, root) {
  const extension = client === 'react' ? '.tsx' : '.vue'
  const defaults = {
    fields: {},
    pages: builtinPages(client, options),
    slots: builtins(client, 'slots', slots),
  }
  const discoveredPages = options.pagesDir
    ? discoverPages(resolve(root, options.pagesDir), extension, options.pages ?? {})
    : {}
  const discoveredFields = options.fieldsDir
    ? discoverNamed(resolve(root, options.fieldsDir), extension, 'app.field', 'Field', { ...options.cells, ...options.fields })
    : {}
  const discoveredCells = options.cellsDir
    ? discoverNamed(resolve(root, options.cellsDir), extension, 'app.cell', 'Cell', { ...options.fields, ...options.cells })
    : {}
  const discoveredWidgets = options.widgetsDir
    ? discoverNamed(resolve(root, options.widgetsDir), extension, 'app.widget', 'Widget', options.slots ?? {})
    : {}
  const discoveredByKind = {
    fields: { ...discoveredFields, ...discoveredCells },
    pages: discoveredPages,
    slots: discoveredWidgets,
  }
  const automatic = Object.keys(discoveredPages)
  const ids = new Set()
  for (const ext of options.extensions ?? []) {
    if (typeof ext?.id !== 'string' || !ext.id.trim() || ext.id !== ext.id.trim()) {
      throw new Error('Flint extension requires a non-empty id without surrounding whitespace')
    }
    if (['Flint', 'application'].includes(ext.id)) throw new Error('Reserved Flint extension id: ' + ext.id)
    if (ids.has(ext.id)) throw new Error('Duplicate Flint extension: ' + ext.id)
    ids.add(ext.id)
  }
  const registries = Object.create(null)
  const sources = Object.create(null)
  for (const [kind, builtin] of Object.entries(defaults)) {
    // Preserve explicit app overrides, including false, for built-in and local components.
    const local = kind === 'fields'
      ? { ...discoveredByKind[kind], ...options.cells, ...options.fields }
      : { ...discoveredByKind[kind], ...options[kind] }
    const owners = new Map(Object.keys(builtin).map(name => [name, 'Flint']))
    for (const name of Object.keys(local)) owners.set(name, 'application')
    for (const ext of options.extensions ?? []) {
      for (const [name, path] of Object.entries(ext[kind] ?? {})) {
        const owner = kind === 'pages' && name.startsWith('Flint/') ? 'Flint' : owners.get(name)
        if (owner) throw new Error(`Flint ${kind} "${name}" conflict: ${owner} and ${ext.id}`)
        if (!name.trim() || name === '__proto__' || typeof path !== 'string' || !path.trim() || path.startsWith('.')) {
          throw new Error(`Invalid ${kind} "${name}" in ${ext.id}. Use a package import or absolute path.`)
        }
        owners.set(name, ext.id)
        local[name] = path
        if (kind === 'pages') automatic.push(name)
      }
    }
    // Check all package collisions before applying deliberate host replacements.
    for (const [name, path] of Object.entries(options.overrides?.[kind] ?? {})) {
      if (!ids.has(owners.get(name))) throw new Error(`Unknown Flint ${kind} override "${name}"`)
      if (typeof path !== 'string' || !path.trim()) throw new Error(`Invalid Flint ${kind} override "${name}"`)
      owners.set(name, 'application')
      local[name] = path
    }
    registries[kind] = registry(builtin, local)
    const contributions = registries[kind].filter(([name]) => owners.get(name) !== 'Flint')
    if (contributions.length) sources[kind] = Object.fromEntries(contributions.map(([name]) => [name, owners.get(name)]))
  }
  // The guest document may use the host layout without pulling the entire
  // authenticated slot registry and its settings editors into the login page.
  registries['guest-slots'] = registries.slots.filter(([name]) => name === 'flint.guest.layout')
  const messages = resolveMessages(options.extensions ?? [], options.overrides, sources)
  const provenance = {}
  if (ids.size) provenance.extensions = [...ids]
  if (Object.keys(sources).length) provenance.owners = sources
  return { registries, automatic: automatic.sort(), provenance, messages }
}

function flintRegistry(client, options) {
  const prefix = '\0virtual:flint-'
  let root, automatic, registries, provenance, messages

  function refresh() {
    const resolved = resolveRegistries(client, options, root)
    registries = resolved.registries
    automatic = resolved.automatic
    provenance = resolved.provenance
    messages = resolved.messages
  }

  return {
    name: 'flint-registry',
    // The type checker cannot see imports generated by the virtual modules.
    // Include the original package sources even when the app replaces a component.
    api: {
      client,
      componentImports() {
        const imports = new Set()
        for (const kind of ['fields', 'pages', 'slots']) {
          for (const extension of options.extensions ?? []) {
            for (const path of Object.values(extension[kind] ?? {})) imports.add(path)
          }
          for (const [, component] of registries[kind]) {
            if (typeof component === 'string') imports.add(component)
          }
        }
        return [...imports].sort()
      },
    },
    config(_, { command }) {
      if (command === 'serve') return { base: '/' }
    },
    configResolved(config) {
      root = config.root
      refresh()
    },
    configureServer(server) {
      const watchedDirs = [options.pagesDir, options.fieldsDir, options.cellsDir, options.widgetsDir]
        .filter(Boolean)
        .map(dir => normalizePath(resolve(root, dir)))
      if (watchedDirs.length) {
        const onFileTopologyChange = file => {
          const normalized = normalizePath(file)
          if (!watchedDirs.some(dir => normalized === dir || normalized.startsWith(dir + '/'))) return
          refresh()
          for (const kind of ['pages', 'fields', 'slots', 'guest-slots']) {
            const mod = server.moduleGraph.getModuleById(prefix + kind)
            if (mod) server.moduleGraph.invalidateModule(mod)
          }
          server.ws.send({ type: 'full-reload' })
        }
        server.watcher.on('add', onFileTopologyChange)
        server.watcher.on('unlink', onFileTopologyChange)
      }

      if (options.hotFile === false) return
      const hotPath = resolve(root, typeof options.hotFile === 'string' && options.hotFile ? options.hotFile : 'hot')
      let wrote = false
      const cleanup = () => {
        if (!wrote) return
        wrote = false
        try { rmSync(hotPath, { force: true }) } catch {}
      }
      server.httpServer?.once('listening', () => {
        const address = server.httpServer?.address()
        if (!address || typeof address === 'string') return
        const protocol = server.config.server.https ? 'https' : 'http'
        const rawHost = typeof server.config.server.host === 'string' && server.config.server.host !== '0.0.0.0' && server.config.server.host !== '::'
          ? server.config.server.host
          : (address.address === '::' || address.address === '0.0.0.0' || address.address === '::1' ? '127.0.0.1' : address.address)
        const host = rawHost.includes(':') ? `[${rawHost}]` : rawHost
        mkdirSync(dirname(hotPath), { recursive: true })
        writeFileSync(hotPath, `${protocol}://${host}:${address.port}\n`, 'utf8')
        wrote = true
      })
      server.httpServer?.once('close', cleanup)
      process.once('exit', cleanup)
      process.once('SIGINT', () => { cleanup(); process.exit(130) })
      process.once('SIGTERM', () => { cleanup(); process.exit(143) })
    },
    resolveId(id) {
      const key = id.replace(/^virtual:flint-/, '')
      if (key !== id && Object.hasOwn(registries, key)) return prefix + key
    },
    load(id) {
      if (!id.startsWith(prefix)) return
      const kind = id.slice(prefix.length)
      const entries = registries[kind]
      if (!entries) return
      if (kind === 'pages') {
        const pairs = entries.map(([key, component]) => {
          if (typeof component !== 'string') {
            return `[${JSON.stringify(key)}, () => import(${JSON.stringify(component.path)}).then(m => m[${JSON.stringify(component.name)}])]`
          }
          const path = isAbsolute(component) || component.startsWith('.')
            ? normalizePath(resolve(root, component))
            : component
          return `[${JSON.stringify(key)}, () => import(${JSON.stringify(path)}).then(m => m.default ?? m)]`
        })
        return `export const extensionMessages = ${JSON.stringify(messages)}\nexport const automaticPages = ${JSON.stringify(automatic)}\nexport default Object.assign(Object.create(null), Object.fromEntries([${pairs.join(',')}]))`
      }
      const imports = entries.map(([, component], index) => {
        if (typeof component !== 'string') {
          return `import { ${component.name} as entry${index} } from ${JSON.stringify(component.path)}`
        }
        const path = isAbsolute(component) || component.startsWith('.')
          ? normalizePath(resolve(root, component))
          : component
        return `import entry${index} from ${JSON.stringify(path)}`
      })
      const props = entries.map(([key], index) => `${JSON.stringify(key)}:{enumerable:true,get:()=>entry${index}}`)
      return `${imports.join('\n')}\nexport default Object.defineProperties(Object.create(null),{${props.join(',')}})`
    },
    generateBundle() {
      const keys = entries => entries.map(([key]) => key)
      this.emitFile({
        type: 'asset',
        fileName: 'flint-manifest.json',
        source: JSON.stringify({
          client,
          ...sdkMetadata(client),
          components: keys(registries.fields),
          pages: keys(registries.pages),
          slots: keys(registries.slots),
          ...provenance,
        }) + '\n',
      })
    },
  }
}

// Only load the appearance and brand editors when their page or slot
// is displayed. Lists and forms need just the shared shell and theme.
const coreChunkPattern = /(?:\/(?:src|flint-(?:react|vue))\/(?:shared\/(?:appearance|boot|contracts|display|feedback|feedbackView|icons|inbox|locale|monitor|navigation|navigationBadges|operations|page|panelRequest|recordNavigation|request|rolePreview|search|settings|settingsDraft|workspace|writeState)|(?:react|vue)\/(?:Account|Alert|Badge|Brand|Breadcrumbs|Button|CustomPage|DialogSurface|DisplaySetting|Drawer|FormField|Icon|LocaleControl|LocaleSetting|ModeSelect|Modal|Navigation|NotificationBell|NotificationBellSlot|NotificationList|OperationIndicator|PageHeader|Panel|Search|SettingsControls|Shell|ShellSlots|SlotOutlet|Tabs|ThemeControl|ThemeSetting|Version|locale|slots|uiPrimitives))\.(?:tsx?|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|^\0virtual:flint-slots$)/

function flintOutput() {
  const layerHeader = '@layer theme,base,datagrid,flint.tokens,flint.base,flint.layout,flint.components,flint.utilities,components,utilities;'
  const existing = /@layer\s+(?:theme\s*,\s*base\s*,\s*)?datagrid\s*,\s*flint\.tokens\s*,\s*flint\.base\s*,\s*flint\.layout\s*,\s*flint\.components\s*,\s*flint\.utilities(?:\s*,\s*components\s*,\s*utilities)?\s*;/g
  return {
    name: 'flint-output',
    enforce: 'post',
    generateBundle: {
      order: 'post',
      handler(_, bundle) {
        const style = bundle?.['style.css']
        if (style && style.type === 'asset' && typeof style.source === 'string') {
          style.source = layerHeader + style.source.replace(existing, '')
        }
        // The typefaces ship inside the SDK, outside the dependency graph
        // used by Vite to generate the distribution's notices.
        const notices = bundle['third-party-notices.md']
        if (notices && notices.type === 'asset') {
          for (const font of ['inter', 'manrope', 'fira-code']) {
            const license = readFileSync(new URL(`shared/fonts/${font}-OFL.txt`, source), 'utf8')
            notices.source += `\n## ${font} (OFL-1.1)\n\n${license.trim().replaceAll('\r\n', '\n')}\n`
          }
        }
        // Include lazy pages, shared chunks and imported assets. Hash only
        // after CSS has its final layer order. The manifest cannot hash itself.
        const manifest = bundle['flint-manifest.json']
        const assetHashes = Object.create(null)
        for (const name of Object.keys(bundle).sort()) {
          if (name === 'flint-manifest.json') continue
          const file = bundle[name]
          assetHashes[name] = createHash('sha256').update(file.type === 'chunk' ? file.code : file.source).digest('hex')
        }
        manifest.source = JSON.stringify({ ...JSON.parse(manifest.source), assetHashes }) + '\n'
      },
    },
  }
}

function vendorModules(extensions = []) {
  const vendor = /node_modules\/(?!@assurrussa\/flint-)/
  if (!extensions.length) return vendor
  // A packaged page imports the SDK, which itself imports React/Vue.
  // Grouping that page with the framework creates a startup cycle and
  // forces the page to load eagerly. Let the bundler split package code.
  const packages = new Set()
  for (const extension of extensions) {
    for (const entries of [extension?.fields, extension?.pages, extension?.slots]) {
      for (const specifier of Object.values(entries ?? {})) {
        if (typeof specifier !== 'string') continue
        const path = normalizePath(specifier).split('/node_modules/').at(-1)
        if (path && !isAbsolute(path)) packages.add(packageName(path))
      }
    }
  }
  return id => {
    const path = normalizePath(id).split('/node_modules/').at(-1)
    return vendor.test(id) && !path.startsWith('@assurrussa/flint-') && !packages.has(packageName(path))
  }
}

function packageName(path) {
  return path.split('/', path.startsWith('@') ? 2 : 1).join('/')
}

export async function flintBuild(client, { entry = './app.ts', outDir = 'dist', ...options } = {}) {
  const framework = client === 'react' ? await import('@vitejs/plugin-react') : await import('@vitejs/plugin-vue')
  return {
    base: '/vendor/flint/',
    publicDir: false,
    plugins: [framework.default(), flintRegistry(client, options), flintOutput()],
    build: {
      outDir,
      emptyOutDir: true,
      license: { fileName: 'third-party-notices.md' },
      cssCodeSplit: false,
      rolldownOptions: {
        input: entry,
        output: {
          entryFileNames: 'app.js',
          chunkFileNames: 'assets/[name]-[hash].js',
          assetFileNames: asset => asset.names.some(name => name.endsWith('.css'))
            ? 'style.css'
            : 'assets/[name]-[hash][extname]',
          codeSplitting: {
            includeDependenciesRecursively: false,
            groups: [
              {
                name: 'locale-ru',
                test: /\/shared\/(?:locales\/ru|(?:gallery|review|history|account|form|grid)Locale)\.(?:ts|js)$/,
                priority: 40,
              },
              {
                name: 'richtext-tiptap',
                // The React/Vue shells, upload adapter and labels are used by
                // ordinary forms. Only group the dynamically mounted engines here.
                test: /@tiptap|prosemirror|\/shared\/(?:richText(?!(?:Upload|FormattingLabels|Links)\.(?:ts|js)$)[^/]*|htmlEditor|editHistory)\.(?:ts|js)$/,
                priority: 40,
              },
              {
                name: 'tus-upload',
                test: /tus-js-client|\/shared\/tusUpload\.(?:ts|js)$/,
                priority: 40,
              },
              {
                name: 'markdown-editor',
                test: /\/(?:MarkdownEditor|MarkdownInlineNodes)\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/markdown\.(?:ts|js)$/,
                priority: 40,
              },
              {
                name: 'code-editor',
                test: /\/CodeEditor\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/code\.(?:ts|js)$/,
                priority: 40,
              },
              {
                name: 'access-security',
                test: /\/(?:AccessPage|AdministratorsPage|InvitationSettingsPage|RolePermissions|SecurityPage|StaffProfilesPage)\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/(?:access|accessPermissions|accessTabs|administrators|accountSecurity|invitationSettings|staffProfiles)\.(?:ts|js)$/,
                priority: 30,
              },
              {
                name: 'mcp',
                test: /\/(?:MCPClientsPage|MCPKeysPage|MCPProposalsPage|MCPResources)\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/mcp(?:Clients|Keys|Proposals|Settings)\.(?:ts|js)$/,
                priority: 30,
              },
              {
                name: 'monitors',
                test: /\/(?:MonitorPage|MonitorCell|OperationsPage|AuditLogPage|NotificationsPage|NotificationPreferencesPage)\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/notificationPreferences\.(?:ts|js)$/,
                priority: 30,
              },
              {
                name: 'gallery',
                test: /\/GalleryPage\.(?:tsx|vue(?:_vue_type_[^/]+)?\.js|vue|js)(?:\?|$)|\/shared\/gallery\.(?:ts|js)$/,
                priority: 30,
              },
              {
                name: 'datagrid',
                test: /\/datagrid\//,
                priority: 25,
              },
              {
                name: 'flint-document',
                // Shared by app.js and lazy guest pages. Keep this edge
                // versioned even when the host supplies its own guest layout.
                test: /\/shared\/(?:guest|csrf|panelPath)\.(?:ts|js)$|vite\/preload-helper/,
                priority: 22,
              },
              {
                name: 'flint-core',
                test: coreChunkPattern,
                priority: 20,
              },
              {
                name: 'vendor',
                test: vendorModules(options.extensions),
                priority: 10,
              },
            ],
          },
        },
      },
    },
  }
}
