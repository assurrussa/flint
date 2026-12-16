import type { FieldChoice } from './contracts.ts'
import type { ChoiceValue } from './choiceSearch.ts'

export interface TreeNode {
  id: string
  parentId?: string | null
  label: string
  hasChildren: boolean
  selectable: boolean
  disabledReason?: string
  path?: string[]
}

export interface TreePage {
  nodes: TreeNode[]
  truncated?: boolean
}

export type TreeSource =
  | string
  | ((query: { parent?: string, q?: string }, signal: AbortSignal) => Promise<TreePage>)

export interface TreePickerProps {
  id: string
  label: string
  source?: TreeSource
  choices?: FieldChoice[]
  value?: ChoiceValue
  multiple?: boolean
  leafOnly?: boolean
  minItems?: number
  maxItems?: number
  required?: boolean
  nullable?: boolean
  disabled?: boolean
  errorId?: string
}

export interface VisibleTreeRow {
  node: TreeNode
  level: number
  expanded: boolean
  loading: boolean
  selected: boolean
  indeterminate: boolean
}

export interface TreePickerState {
  open: boolean
  term: string
  loadingRoots: boolean
  searching: boolean
  loadingParents: Record<string, boolean>
  error?: string
  truncated: boolean
  roots: TreeNode[]
  childrenByParent: Record<string, TreeNode[]>
  searchResults: TreeNode[]
  expanded: Record<string, boolean>
  activeId?: string
  labels: Record<string, string>
}

const rootKey = ''
const maxTreeDepth = 32

function isValidNode(value: unknown): value is TreeNode {
  if (!value || typeof value !== 'object') return false
  const node = value as Record<string, unknown>
  return typeof node.id === 'string' && node.id !== '' &&
    typeof node.label === 'string' &&
    typeof node.hasChildren === 'boolean' &&
    typeof node.selectable === 'boolean' &&
    (node.disabledReason === undefined || typeof node.disabledReason === 'string') &&
    (node.parentId === undefined || node.parentId === null || typeof node.parentId === 'string') &&
    (node.path === undefined || (Array.isArray(node.path) && node.path.every(item => typeof item === 'string')))
}

function parseTreePage(payload: unknown): TreePage {
  if (!payload || typeof payload !== 'object') throw new Error('Invalid tree response')
  const raw = payload as Record<string, unknown>
  if (!Array.isArray(raw.nodes) || !raw.nodes.every(isValidNode)) throw new Error('Invalid tree nodes')
  return {
    nodes: raw.nodes,
    truncated: Boolean(raw.truncated),
  }
}

async function fetchTreeSource(
  source: TreeSource,
  query: { parent?: string, q?: string },
  signal: AbortSignal,
): Promise<TreePage> {
  if (typeof source === 'function') {
    return parseTreePage(await source(query, signal))
  }
  const base = typeof location === 'object' && location.href ? location.href : 'http://localhost/'
  const url = new URL(source, base)
  if (typeof location === 'object' && location.origin && url.origin !== location.origin) {
    throw new Error('Cross-origin tree source blocked')
  }
  if (query.parent) url.searchParams.set('parent', query.parent)
  if (query.q) url.searchParams.set('q', query.q)
  const response = await fetch(url.toString(), {
    headers: { Accept: 'application/json' },
    cache: 'no-store',
    redirect: 'error',
    signal,
  })
  if (!response.ok) throw new Error('Tree lookup failed')
  return parseTreePage(await response.json())
}

export function selectedTreeIds(value: ChoiceValue | undefined, multiple: boolean): string[] {
  if (multiple) {
    return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string' && item !== '') : []
  }
  return typeof value === 'string' && value !== '' ? [value] : []
}

function branchHasSelectedDescendant(
  parentId: string,
  childrenByParent: Record<string, TreeNode[]>,
  selectedSet: Set<string>,
  visited: Set<string>,
  depth: number,
): boolean {
  if (depth >= maxTreeDepth || visited.has(parentId)) return false
  visited.add(parentId)
  const kids = childrenByParent[parentId]
  if (!kids) return false
  for (const child of kids) {
    if (selectedSet.has(child.id)) return true
    if (branchHasSelectedDescendant(child.id, childrenByParent, selectedSet, visited, depth + 1)) return true
  }
  return false
}

export function buildVisibleTreeRows(
  state: TreePickerState,
  selected: string[],
  multiple: boolean,
): VisibleTreeRow[] {
  const selectedSet = new Set(selected)
  if (state.term.trim() !== '') {
    return state.searchResults.map(node => ({
      node,
      level: 1,
      expanded: false,
      loading: false,
      selected: selectedSet.has(node.id),
      indeterminate: false,
    }))
  }
  const rows: VisibleTreeRow[] = []
  const walk = (nodes: TreeNode[], level: number, ancestors: Set<string>) => {
    if (level > maxTreeDepth) return
    for (const node of nodes) {
      if (ancestors.has(node.id)) continue
      const expanded = !!state.expanded[node.id]
      const isSelected = selectedSet.has(node.id)
      const indeterminate = multiple && !isSelected &&
        branchHasSelectedDescendant(node.id, state.childrenByParent, selectedSet, new Set(ancestors), level)
      rows.push({
        node,
        level,
        expanded,
        loading: !!state.loadingParents[node.id],
        selected: isSelected,
        indeterminate,
      })
      if (expanded) {
        const kids = state.childrenByParent[node.id]
        if (kids && kids.length > 0) {
          const nextAncestors = new Set(ancestors)
          nextAncestors.add(node.id)
          walk(kids, level + 1, nextAncestors)
        }
      }
    }
  }
  walk(state.roots, 1, new Set())
  return rows
}

export function createTreePicker(onChange?: () => void) {
  let source: TreeSource | undefined
  let state: TreePickerState = {
    open: false,
    term: '',
    loadingRoots: false,
    searching: false,
    loadingParents: {},
    truncated: false,
    roots: [],
    childrenByParent: {},
    searchResults: [],
    expanded: {},
    labels: {},
  }
  let rootsLoaded = false
  let searchTimer: ReturnType<typeof setTimeout> | undefined
  let searchAbort: AbortController | undefined
  const parentAborts = new Map<string, AbortController>()
  const listeners = new Set<() => void>()

  function publish(patch: Partial<TreePickerState>) {
    state = { ...state, ...patch }
    onChange?.()
    listeners.forEach(fn => fn())
  }

  function rememberNodes(nodes: TreeNode[]) {
    const nextLabels = { ...state.labels }
    let changed = false
    for (const node of nodes) {
      const displayLabel = node.path?.length ? `${node.path.join(' / ')} / ${node.label}` : node.label
      if (nextLabels[node.id] !== displayLabel) {
        nextLabels[node.id] = displayLabel
        changed = true
      }
    }
    return changed ? nextLabels : state.labels
  }

  function abortAll() {
    if (searchTimer) {
      clearTimeout(searchTimer)
      searchTimer = undefined
    }
    searchAbort?.abort()
    searchAbort = undefined
    parentAborts.forEach(ctrl => ctrl.abort())
    parentAborts.clear()
  }

  function configure(nextSource: TreeSource | undefined, initialChoices: FieldChoice[] = []) {
    if (nextSource !== source) {
      abortAll()
      source = nextSource
      rootsLoaded = false
      const labels: Record<string, string> = {}
      for (const choice of initialChoices) labels[choice.value] = choice.label
      publish({
        open: false,
        term: '',
        loadingRoots: false,
        searching: false,
        loadingParents: {},
        error: undefined,
        truncated: false,
        roots: [],
        childrenByParent: {},
        searchResults: [],
        expanded: {},
        activeId: undefined,
        labels,
      })
      return
    }
    if (initialChoices.length > 0) {
      let changed = false
      const labels = { ...state.labels }
      for (const choice of initialChoices) {
        if (!labels[choice.value]) {
          labels[choice.value] = choice.label
          changed = true
        }
      }
      if (changed) publish({ labels })
    }
  }

  async function loadRoots() {
    if (!source || rootsLoaded || state.loadingRoots) return
    parentAborts.get(rootKey)?.abort()
    const ctrl = new AbortController()
    parentAborts.set(rootKey, ctrl)
    publish({ loadingRoots: true, error: undefined })
    try {
      const page = await fetchTreeSource(source, {}, ctrl.signal)
      if (ctrl.signal.aborted) return
      rootsLoaded = true
      publish({
        loadingRoots: false,
        roots: page.nodes,
        truncated: !!page.truncated,
        labels: rememberNodes(page.nodes),
        activeId: state.activeId ?? page.nodes[0]?.id,
      })
    } catch {
      if (!ctrl.signal.aborted) {
        publish({ loadingRoots: false, error: 'Could not load tree options.' })
      }
    } finally {
      if (parentAborts.get(rootKey) === ctrl) parentAborts.delete(rootKey)
    }
  }

  async function open() {
    if (!state.open) publish({ open: true, error: undefined })
    await loadRoots()
  }

  function close() {
    if (state.open) publish({ open: false })
  }

  async function toggleExpand(nodeId: string) {
    if (state.expanded[nodeId]) {
      const next = { ...state.expanded }
      delete next[nodeId]
      publish({ expanded: next })
      return
    }
    publish({ expanded: { ...state.expanded, [nodeId]: true }, error: undefined })
    if (!source || Object.hasOwn(state.childrenByParent, nodeId) || state.loadingParents[nodeId]) return
    parentAborts.get(nodeId)?.abort()
    const ctrl = new AbortController()
    parentAborts.set(nodeId, ctrl)
    publish({ loadingParents: { ...state.loadingParents, [nodeId]: true } })
    try {
      const page = await fetchTreeSource(source, { parent: nodeId }, ctrl.signal)
      if (ctrl.signal.aborted) return
      const nextLoading = { ...state.loadingParents }
      delete nextLoading[nodeId]
      publish({
        loadingParents: nextLoading,
        childrenByParent: { ...state.childrenByParent, [nodeId]: page.nodes },
        labels: rememberNodes(page.nodes),
      })
    } catch {
      if (!ctrl.signal.aborted) {
        const nextLoading = { ...state.loadingParents }
        delete nextLoading[nodeId]
        publish({ loadingParents: nextLoading, error: 'Could not load child items.' })
      }
    } finally {
      if (parentAborts.get(nodeId) === ctrl) parentAborts.delete(nodeId)
    }
  }

  async function runSearch(term: string) {
    if (!source) return
    searchAbort?.abort()
    const ctrl = new AbortController()
    searchAbort = ctrl
    publish({ searching: true, error: undefined })
    try {
      const page = await fetchTreeSource(source, { q: term }, ctrl.signal)
      if (ctrl.signal.aborted) return
      publish({
        searching: false,
        searchResults: page.nodes,
        truncated: !!page.truncated,
        labels: rememberNodes(page.nodes),
        activeId: page.nodes[0]?.id,
      })
    } catch {
      if (!ctrl.signal.aborted) {
        publish({ searching: false, searchResults: [], error: 'Could not search tree options.' })
      }
    } finally {
      if (searchAbort === ctrl) searchAbort = undefined
    }
  }

  function setTerm(nextTerm: string, debounceMs = 180) {
    if (searchTimer) {
      clearTimeout(searchTimer)
      searchTimer = undefined
    }
    const trimmed = nextTerm.trim()
    publish({ term: nextTerm, error: undefined })
    if (trimmed === '') {
      searchAbort?.abort()
      searchAbort = undefined
      publish({ searching: false, searchResults: [], activeId: state.roots[0]?.id })
      return
    }
    if (debounceMs <= 0) {
      void runSearch(trimmed)
      return
    }
    searchTimer = setTimeout(() => {
      searchTimer = undefined
      void runSearch(trimmed)
    }, debounceMs)
  }

  function setActive(id: string | undefined) {
    if (state.activeId !== id) publish({ activeId: id })
  }

  function selectNode(
    node: TreeNode,
    currentValue: ChoiceValue | undefined,
    multiple: boolean,
    maxItems?: number,
  ): ChoiceValue | undefined {
    if (!node.selectable) return undefined
    const selected = selectedTreeIds(currentValue, multiple)
    if (!multiple) {
      return node.id
    }
    if (selected.includes(node.id)) {
      return selected.filter(item => item !== node.id)
    }
    if (maxItems && maxItems > 0 && selected.length >= maxItems) {
      if (maxItems === 1) return [node.id]
      return undefined
    }
    return [...selected, node.id]
  }

  function removeId(id: string, currentValue: ChoiceValue | undefined, multiple: boolean): ChoiceValue {
    if (!multiple) return null
    return selectedTreeIds(currentValue, true).filter(item => item !== id)
  }

  return {
    getState: () => state,
    subscribe: (listener: () => void) => {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    configure,
    open,
    close,
    toggleExpand,
    setTerm,
    setActive,
    selectNode,
    removeId,
    dispose: abortAll,
  }
}

export type TreePickerController = ReturnType<typeof createTreePicker>
