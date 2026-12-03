import { translate, type Language, type Parameters } from './locale.ts'
import { requestJSON } from './request.ts'

export const appearanceURL = '/admin/settings/appearance'
export const palettes = {
  ocean: 'Ocean',
  graphite: 'Graphite',
  emerald: 'Emerald',
  violet: 'Violet',
  mono: 'Mono',
} as const
export const modes = {
  system: 'System',
  light: 'Light',
  dark: 'Dark',
} as const
export const fills = {
  palette: 'From palette',
  solid: 'Solid color',
  gradient: 'Gradient',
} as const

export type Palette = keyof typeof palettes
export type Mode = keyof typeof modes

export function nextMode(mode: Mode): Mode {
  return mode === 'system' ? 'light' : mode === 'light' ? 'dark' : 'system'
}
export type Fill = keyof typeof fills

export interface ProjectAppearance {
  palette: Palette
  fill: Fill
  start: string
  end: string
  revision: string
}

export interface Appearance {
  project: ProjectAppearance
  mode: Mode
  modeRevision: string
  canEditProject: boolean
}

const defaults: Appearance = {
  project: { palette: 'ocean', fill: 'palette', start: '', end: '', revision: '0' },
  mode: 'system',
  modeRevision: '0',
  canEditProject: false,
}

const defaultStops: Record<Palette, [string, string]> = {
  ocean: ['#38BDF8', '#1E3A8A'],
  graphite: ['#475569', '#273445'],
  emerald: ['#137358', '#0B4939'],
  violet: ['#7040A2', '#442367'],
  mono: ['#444444', '#202020'],
}

const hexColor = /^#[0-9a-f]{6}$/i
export const invalidColorMessage = 'Enter a color in #RRGGBB format.'

export function validHexColor(value: string) {
  return value.length === 7 && hexColor.test(value)
}

export function selectFill(project: ProjectAppearance, fill: Fill): ProjectAppearance {
  const [start, end] = defaultStops[project.palette]
  switch (fill) {
    case 'palette': return { ...project, fill, start: '', end: '' }
    case 'solid': return { ...project, fill, start: project.start || start, end: '' }
    case 'gradient': return { ...project, fill, start: project.start || start, end: project.end || end }
  }
}

export function describeProject({ palette, fill, start, end }: ProjectAppearance, language: Language = 'en') {
  const name = palettes[palette]
  if (fill === 'palette') return translate(language, "{palette} with the palette's button fill", { palette: name })
  if (fill === 'solid') return translate(language, '{palette} with solid {start} buttons', { palette: name, start })
  return translate(language, '{palette} with gradient buttons from {start} to {end}', { palette: name, start, end })
}

function channels(hex: string) {
  return [1, 3, 5].map(index => Number.parseInt(hex.slice(index, index + 2), 16) / 255)
}

function luminance(rgb: number[]) {
  const linear = rgb.map(value => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]
}

export function primaryFillStyle(project: ProjectAppearance): Record<string, string> {
  const { fill, start, end } = project
  if (fill === 'palette' || !validHexColor(start)) return {}

  if (fill === 'solid') {
    return {
      '--flint-custom-fill': `linear-gradient(${start}, ${start})`,
      '--flint-custom-foreground': (luminance(channels(start)) + 0.05) / 0.05 >= 4.5 ? '#000' : '#fff',
    }
  }

  if (!validHexColor(end)) return {}

  // The sRGB gradient cannot be brighter than its brightest endpoint.
  // Find a scrim that keeps white text at least 4.5:1 across both stops.
  const endpoints = [channels(start), channels(end)]
  let scrim = 0
  while (endpoints.some(rgb => 1.05 / (luminance(rgb.map(channel => channel * (1 - scrim / 100))) + 0.05) < 4.5)) {
    scrim++
  }
  const shade = `rgb(0 0 0 / ${scrim}%)`
  return {
    '--flint-custom-fill': `linear-gradient(${shade}, ${shade}), linear-gradient(135deg in srgb, ${start}, ${end})`,
    '--flint-custom-foreground': '#fff',
  }
}

interface AppearanceState extends Appearance {
  savingMode: boolean
  modeError: string
}

// The store lives for the mounted admin application. Revisiting history
// entries cannot roll back choices already saved in this application.
let state: AppearanceState = { ...defaults, savingMode: false, modeError: '' }
let received = false
let confirmedMode = { mode: defaults.mode, modeRevision: defaults.modeRevision }
const subscribers = new Set<() => void>()

function announce(patch: Partial<AppearanceState>) {
  state = { ...state, ...patch }
  if (typeof document !== 'undefined') {
    const html = document.documentElement
    html.dataset.palette = state.project.palette
    html.dataset.themeMode = state.mode
    const fill = primaryFillStyle(state.project)
    for (const token of ['--flint-custom-fill', '--flint-custom-foreground']) {
      if (Object.hasOwn(fill, token)) html.style.setProperty(token, fill[token])
      else html.style.removeProperty(token)
    }
  }
  for (const subscriber of subscribers) subscriber()
}

export const currentAppearance = {
  getState: () => state,
  subscribe(listener: () => void) {
    subscribers.add(listener)
    return () => { subscribers.delete(listener) }
  },
  receive(appearance?: Appearance) {
    if (!appearance) return
    const project = !received || BigInt(appearance.project.revision) > BigInt(state.project.revision)
      ? appearance.project
      : state.project
    if (!received || BigInt(appearance.modeRevision) > BigInt(confirmedMode.modeRevision)) {
      confirmedMode = { mode: appearance.mode, modeRevision: appearance.modeRevision }
    }
    const mode = state.savingMode ? state.mode : confirmedMode.mode
    const modeRevision = confirmedMode.modeRevision
    const { canEditProject } = appearance
    received = true
    if (state.project !== project || state.mode !== mode
        || state.modeRevision !== modeRevision || state.canEditProject !== canEditProject) {
      announce({ project, mode, modeRevision, canEditProject })
    }
  },
  setProject(project: ProjectAppearance) {
    if (BigInt(project.revision) >= BigInt(state.project.revision)) announce({ project })
  },
  async setMode(mode: Mode, url = appearanceURL + '/mode') {
    if (state.savingMode || state.mode === mode) return
    announce({ mode, savingMode: true, modeError: '' })
    try {
      const { response, data } = await requestJSON<typeof confirmedMode>(
        url, 'POST', { mode },
      )
      if (!response.ok || !data.mode || !data.modeRevision) {
        throw new Error('Color mode was not saved')
      }
      if (BigInt(data.modeRevision) >= BigInt(confirmedMode.modeRevision)) {
        confirmedMode = { mode: data.mode, modeRevision: data.modeRevision }
      }
      announce({ ...confirmedMode, savingMode: false })
    } catch {
      announce({ ...confirmedMode, savingMode: false, modeError: 'Could not save your color mode.' })
    }
  },
}

type ProjectState = {
  draft: ProjectAppearance
  dirty: boolean
  invalidColors: Partial<Record<'start' | 'end', boolean>>
  conflict?: ProjectAppearance
  busy: boolean
  errors: Partial<Record<keyof ProjectAppearance, string>>
  errorCodes: Partial<Record<keyof ProjectAppearance, string>>
  errorParams: Partial<Record<keyof ProjectAppearance, Parameters>>
  code?: string
  message: string
  error: boolean
}

export function createProjectEditor(initial: ProjectAppearance) {
  let saved = initial
  let state: ProjectState = { draft: { ...initial }, dirty: false, invalidColors: {}, busy: false, errors: {}, errorCodes: {}, errorParams: {}, message: '', error: false }
  const listeners = new Set<() => void>()

  function show(patch: Partial<ProjectState>) {
    state = { ...state, ...patch }
    for (const listener of listeners) listener()
  }

  function set(patch: Partial<ProjectAppearance>) {
    if (state.busy) return
    const draft = { ...state.draft, ...patch }
    const dirty = draft.palette !== saved.palette || draft.fill !== saved.fill
      || draft.start.toUpperCase() !== saved.start.toUpperCase() || draft.end.toUpperCase() !== saved.end.toUpperCase()
    const invalidColors = {
      start: draft.fill !== 'palette' && !validHexColor(draft.start),
      end: draft.fill === 'gradient' && !validHexColor(draft.end),
    }
    show({ draft, dirty, invalidColors, errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '' })
  }

  async function submit(useFreshRevision = false) {
    if (state.busy || state.invalidColors.start || state.invalidColors.end) return
    if (state.conflict ? !useFreshRevision : !state.dirty) return
    const revision = useFreshRevision ? state.conflict?.revision : state.draft.revision
    show({ busy: true, errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '', error: false })
    try {
      const { response, data } = await requestJSON<{
        project: ProjectAppearance
        errors: ProjectState['errors']
        errorCodes: ProjectState['errorCodes']
        errorParams: ProjectState['errorParams']
        code: string
        message: string
      }>(appearanceURL, 'PATCH', { ...state.draft, revision })
      if (response.ok && data.project) {
        currentAppearance.setProject(data.project)
        saved = data.project
        show({ draft: { ...saved }, dirty: false, invalidColors: {}, conflict: undefined, message: 'Project appearance saved.' })
      } else if (response.status === 409 && data.project) {
        currentAppearance.setProject(data.project)
        show({ conflict: data.project, message: data.message ?? 'Project appearance changed.', code: data.code, error: true })
      } else {
        show({
          errors: data.errors ?? {},
          errorCodes: data.errorCodes ?? {},
          errorParams: data.errorParams ?? {},
          code: data.code,
          message: data.message ?? 'Could not save project appearance.',
          error: true,
        })
      }
    } catch {
      show({ message: 'Could not confirm the save. Check the current project appearance before retrying.', error: true })
    } finally {
      show({ busy: false })
    }
  }

  return {
    set,
    submit,
    receive(project: ProjectAppearance) {
      if (state.dirty || state.busy || state.conflict || BigInt(project.revision) <= BigInt(saved.revision)) return
      saved = project
      show({ draft: { ...saved }, message: '', error: false })
    },
    discard() {
      if (state.busy) return
      const project = currentAppearance.getState().project
      if (BigInt(project.revision) >= BigInt(saved.revision)) saved = project
      show({ draft: { ...saved }, dirty: false, invalidColors: {}, conflict: undefined, errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '', error: false })
    },
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
  }
}

export type ProjectEditor = ReturnType<typeof createProjectEditor>
