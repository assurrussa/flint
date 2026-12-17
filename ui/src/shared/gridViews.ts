import type { GridLayout, GridNarrowMode, GridPagerData, GridSort } from '../datagrid/contract.ts'
import { normalizeGridLayout, visibleGridColumns } from '../datagrid/layout.ts'
import type { GridView, ListProps, ShellProps } from './contracts.ts'
import { pageURL, resourceFilters, selectedPageSize } from './list.ts'
import { localized, translate } from './locale.ts'
import { readWorkspace, saveWorkspace, workspaceRevision } from './workspace.ts'

export interface GridPreferences {
  narrowMode?: GridNarrowMode
  layout?: GridLayout
  views?: GridView[]
  active?: string
  defaultId?: string
}

type Preferences = GridPreferences

/** The page owns query validation and rendering. Workspace stores only the personal view. */
export function readGridWorkspace(props: ShellProps, key: string) {
  const saved = readWorkspace<GridPreferences>(props, 'grid:' + key)
  // The public result is editable. Keep the confirmed JSON intact, including
  // nested columns and filters, even when the page props are reactive proxies.
  return saved && JSON.parse(JSON.stringify(saved)) as GridPreferences
}

export function saveGridWorkspace(props: ShellProps, key: string, value: GridPreferences) {
  return saveWorkspace(props, 'grid:' + key, value)
}

export interface GridViewsState {
  narrowMode: GridNarrowMode
  layout: GridLayout
  views: { id: string, name: string, personal: boolean }[]
  active: string
  modified: boolean
  defaultID: string
  canSave: boolean
  busy: boolean
  error: string
}

// Carry a deliberately cleared query through filtering and form round trips.
export function gridQueryHint(state: GridViewsState) {
  if (!state.canSave && state.active) return state.active
  return state.defaultID ? '~' : undefined
}

// The server omits default page sizes and first-page positions. A deliberate
// return to either must stay distinct from a fresh visit, including in new tabs.
export function gridViewPager(pager: GridPagerData, state: GridViewsState): GridPagerData {
  if (!state.defaultID) return pager
  const mark = (url: string) => url.includes('?') ? url : url + '?view=~'
  return {
    ...pager,
    first: pager.first && mark(pager.first),
    previous: pager.previous && mark(pager.previous),
    next: pager.next && mark(pager.next),
    links: pager.links?.map(link => link.url ? { ...link, url: mark(link.url) } : link),
    sizes: pager.sizes?.map(choice => ({ ...choice, url: mark(choice.url) })),
  }
}

export function resourceListPager(props: ListProps, state: GridViewsState) {
  const pager = props.gridPager
  if (!pager) return
  if (!pager.refresh) return gridViewPager(pager, state)

  // A counted page can jump straight to the last page. Simple only knows
  // the previous page, which can also be empty after a large jump.
  const navigation: GridPagerData = { sizes: pager.sizes }
  if (!(props.gridScroll?.data ?? props.rows)?.length) {
    if (pager.first) navigation.first = pager.refresh
    else {
      navigation.previous = pager.refresh
      if (props.total < 0 && props.page > 2) navigation.first = pageURL(props, gridQueryHint(state))
    }
  }
  return gridViewPager(navigation, state)
}

const key = (props: ListProps) => 'grid:' + props.resource.key
const fields = (props: ListProps) => props.resource.fields.filter(field => field.read && !field.hideOnIndex)
const drafts = new WeakMap<object, { scope: string, layout: GridLayout }>()

export function gridScope({ resource, workspace }: ListProps) {
  return JSON.stringify([resource.key, resource.url, workspace?.url, workspace?.scope])
}

export function getGridBackgroundColumns(props: ListProps) {
  const draft = drafts.get(props.resource)
  const layout = draft?.scope === gridScope(props) ? draft.layout : undefined
  return visibleGridColumns(fields(props), layout ??
    readWorkspace<Preferences>(props, key(props))?.layout ?? props.resource.presentation?.grid?.layout)
}

// Only replay public, still-supported query parameters. Page positions and selected rows
// belong to the current request, never to a named view.
export function gridViewURL(props: ListProps, view?: GridView) {
  if (!view) return props.resource.url
  const allowed = new Set(resourceFilters(props.resource).map(filter => filter.key))
  const filters = Object.fromEntries(Object.entries(view.filters ?? {}).filter(([k]) => allowed.has(k)))
  const column = view.sort?.replace(/^-/, '')
  const sort: GridSort | undefined = column && fields(props).some(f => f.key === column && f.sortable)
    ? { key: column, direction: view.sort?.startsWith('-') ? 'descending' : 'ascending' } : undefined
  const sizes = props.gridPager?.sizes
  const size = sizes?.find(s => s.size === view.pageSize) ??
    sizes?.find(s => !new URLSearchParams(s.url.split('?')[1]).has('perPage'))
  return pageURL({ ...props, filters, sort, pageSize: size?.size })
}

function snapshotView(props: ListProps, layout: GridLayout, id: string, name: string): GridView {
  const sort = props.sort
  return { id, name, layout, filters: { ...props.filters }, pageSize: selectedPageSize(props),
    sort: sort && (sort.direction === 'descending' ? '-' : '') + sort.key }
}

export function createGridViews(initial: ListProps, navigate: (url: string) => void) {
  let props = initial
  let scope = gridScope(initial)
  let source = { workspace: initial.workspace }
  let settings = readWorkspace<Preferences>(props, key(props)) ?? {}
  const listeners = new Set<() => void>()
  const defaults = () => props.resource.presentation?.grid
  const choices = () => [...(defaults()?.views ?? []), ...(settings.views ?? [])]
  const find = (id?: string) => choices().find(v => v.id === id)
  const text = (message: string) => translate(props.locale ?? 'en', message)
  let saving: symbol | undefined
  let error = ''
  let first = true
  let previousHint: string | null = null
  let disposed = false
  let pending = false
  let nextURL: string | undefined

  const currentLayout = () => settings.layout ?? find(settings.active)?.layout ?? defaults()?.layout

  // Only available columns can be edited. Keep the saved slots and attributes
  // of columns temporarily excluded by a module or policy out of the UI.
  function storedLayout(layout: GridLayout, previous = currentLayout()) {
    const current = normalizeGridLayout(fields(props), layout)
    const available = new Set(current.columns.map(c => c.key))
    let index = 0
    const columns = (previous?.columns ?? []).map(c => available.has(c.key) ? current.columns[index++] : c)
    columns.push(...current.columns.slice(index))
    return { ...current, columns }
  }

  function snapshot(): GridViewsState {
    const active = find(settings.active)
    const layout = normalizeGridLayout(fields(props), currentLayout())
    const views = choices().map(view => ({
      id: view.id, personal: view.id.startsWith('user:'), name: localized(props.locale ?? 'en', view.name, view.names),
    }))
    const modified = !!active && (gridViewURL(props, active) !== pageURL(props) ||
      JSON.stringify(layout) !== JSON.stringify(normalizeGridLayout(fields(props), active.layout ?? defaults()?.layout)))
    return { layout, views, narrowMode: settings.narrowMode ?? 'table', active: active?.id ?? '', modified, defaultID: find(settings.defaultId)?.id ?? '',
      canSave: !!props.workspace?.url, busy: !!saving, error }
  }
  let state = snapshot()
  // Keep a draft and the revision it was based on together, including during
  // Inertia refreshes. A pending save must never borrow a newer revision.
  function receiveSettings() {
    if (saving || !props.workspace || props.workspace === source.workspace) return
    if (workspaceRevision(props, key(props)) < workspaceRevision(source, key(props))) return
    source = { workspace: props.workspace }
    settings = readWorkspace<Preferences>(source, key(props)) ?? {}
    error = ''
  }
  function show() {
    const updated = snapshot()
    drafts.set(props.resource, { scope, layout: updated.layout })
    if (JSON.stringify(updated) === JSON.stringify(state)) return
    state = updated
    for (const listener of listeners) listener()
  }
  function stopSaving() {
    saving = undefined
    pending = false
    nextURL = undefined
  }
  async function persist() {
    if (saving) { pending = true; return }
    if (props.workspace?.url) {
      const request = Symbol()
      saving = request
      show()
      try {
        do {
          pending = false
          await saveWorkspace(source, key(props), settings)
          if (saving !== request) return
        } while (pending)
      } catch (reason) {
        if (saving !== request) return
        // A failed deletion or rename must not ride along on the next
        // autosave. Earlier successful writes in this batch still count.
        settings = readWorkspace<Preferences>(source, key(props)) ?? {}
        stopSaving()
        receiveSettings()
        error = reason instanceof Error ? reason.message : text('Could not save settings.')
        show()
        return
      }
      saving = undefined
      receiveSettings()
      show()
    }
    if (nextURL && !disposed) {
      const url = nextURL
      nextURL = undefined
      navigate(url)
    }
  }
  function commit(patch: Partial<Preferences>) {
    if (disposed) return
    error = ''
    settings = { ...settings, ...patch }
    show()
    void persist()
  }
  function validName(input: string, except?: string) {
    const name = input.trim()
    if (!name || name.length > 80 || state.views.some(v => v.id !== except && v.name.toLowerCase() === name.toLowerCase())) {
      error = text('Choose a unique name of up to 80 characters.')
      show()
      return ''
    }
    return name
  }
  function replace(id: string, update: (view: GridView) => GridView) {
    if (!settings.views?.some(v => v.id === id)) return
    commit({ views: settings.views.map(v => v.id === id ? update(v) : v) })
  }
  return {
    subscribe(listener: () => void) { disposed = false; listeners.add(listener); return () => { listeners.delete(listener) } },
    getSnapshot: () => state,
    setNarrowMode(narrowMode: GridNarrowMode) { commit({ narrowMode }) },
    update(layout: GridLayout) { commit({ layout: storedLayout(layout) }) },
    reset() { commit({ layout: undefined, active: '' }) },
    select(id: string) {
      const view = find(id)
      if (id && !view) return
      nextURL = gridViewURL(props, view)
      // An unfiltered selection must be distinguishable from a fresh visit
      // to the default view. Hosts without Workspace can still choose Go views.
      if ((!props.workspace && view) || (state.defaultID && !nextURL.includes('?'))) {
        nextURL += (nextURL.includes('?') ? '&' : '?') + 'view=' + encodeURIComponent(props.workspace ? '~' : id || '~')
      }
      commit({ active: id, layout: view?.layout })
    },
    save(input: string) {
      const name = validName(input)
      if (!name || !state.canSave) return
      if ((settings.views?.length ?? 0) >= 32) {
        error = text('You can save up to 32 views.')
        show()
        return
      }
      const id = 'user:' + Array.from(crypto.getRandomValues(new Uint8Array(16)), n => n.toString(16).padStart(2, '0')).join('')
      commit({ active: id, views: [...(settings.views ?? []), snapshotView(props, storedLayout(state.layout), id, name)] })
    },
    rename(id: string, input: string) {
      const name = validName(input, id)
      if (name) replace(id, v => ({ ...v, name }))
    },
    overwrite(id: string) { replace(id, v => snapshotView(props, storedLayout(state.layout, v.layout), id, v.name)) },
    remove(id: string) {
      if (!settings.views?.some(v => v.id === id)) return
      commit({ views: settings.views.filter(v => v.id !== id),
        ...(state.active === id && { active: '', layout: undefined }),
        ...(state.defaultID === id && { defaultId: '' }) })
    },
    setDefault(id: string) {
      if (!id || find(id)) commit({ defaultId: id })
    },
    sync(next: ListProps) {
      const nextScope = gridScope(next)
      if (scope !== nextScope) {
        // Revisions are comparable only within one account and list.
        stopSaving()
        scope = nextScope
        source = { workspace: next.workspace }
        settings = readWorkspace<Preferences>(source, key(next)) ?? {}
        error = ''
        previousHint = null
        first = true
      }
      props = next
      const query = new URLSearchParams(typeof location === 'undefined' ? '' : location.search)
      receiveSettings()
      const defaultView = find(settings.defaultId)
      const explicit = query.get('view')
      const changedHint = previousHint !== explicit
      previousHint = explicit
      // The named layout and its query must survive the Inertia remount as
      // one selection, even when another view was last edited on this device.
      if (explicit !== null) {
        const named = find(explicit)
        if (changedHint && named && settings.active !== named.id) settings = { ...settings, active: named.id, layout: named.layout }
      } else if (first && defaultView && !query.size && !props.openRecord) {
        const url = gridViewURL(props, defaultView)
        first = false
        if (url !== pageURL(props)) nextURL = url
        if (settings.active !== defaultView.id ||
          (settings.layout && JSON.stringify(settings.layout) !== JSON.stringify(defaultView.layout))) {
          commit({ active: defaultView.id, layout: defaultView.layout })
          return
        }
        if (nextURL) {
          const target = nextURL
          nextURL = undefined
          navigate(target)
        }
      }
      first = false
      show()
    },
    dispose() { disposed = true; stopSaving(); listeners.clear() },
  }
}
