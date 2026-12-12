import { panelURL } from './panelPath.ts'
import type { FailureDetails } from './contracts.ts'
import { confirmAction, notifyServer, readNotification } from './feedback.ts'
import { currentLocale, feedbackMessage, translate, type Parameters } from './locale.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export const appearanceURL = panelURL('/settings/appearance')
export const palettes = {
  flint: 'Flint',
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

export const buttonFills = {
  palette: 'Theme accent',
  solid: 'Custom color',
  gradient: 'Gradient',
} as const

export function fillSource(project: ProjectAppearance, mode: PreviewMode) {
  if (project.fill !== 'palette') return 'Applies to both modes'
  return project[mode]?.accent ? 'Using the accent for this mode' : 'Using the {palette} palette'
}

export type Palette = keyof typeof palettes
export type Mode = keyof typeof modes

export function nextMode(mode: Mode): Mode {
  return mode === 'system' ? 'light' : mode === 'light' ? 'dark' : 'system'
}
export type Fill = keyof typeof fills
export const appearanceModes = ['light', 'dark'] as const
export type PreviewMode = (typeof appearanceModes)[number]

export interface Background {
  fill: Fill
  start: string
  end: string
}

export interface ModeAppearance {
  accent?: string
  link?: string
  background?: Background
}

export interface ProjectAppearance extends Partial<Record<PreviewMode, ModeAppearance>> {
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
  project: { palette: 'flint', fill: 'palette', start: '', end: '', revision: '0' },
  mode: 'system',
  modeRevision: '0',
  canEditProject: false,
}

const defaultStops: Record<Palette, [string, string]> = {
  flint: ['#1D56B5', '#143E85'],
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

export function selectBackground(project: ProjectAppearance, mode: PreviewMode, fill: Fill): Background {
  const current = project[mode]?.background
  const [start, end] = project.palette === 'flint'
    ? (mode === 'light' ? ['#F3F6FA', '#E1EAF6'] : ['#11151B', '#202630'])
    : (mode === 'light' ? ['#F3F8FD', '#E2EAF4'] : ['#172535', '#243B54'])
  return {
    fill,
    start: fill === 'palette' ? '' : current?.start || start,
    end: fill === 'gradient' ? current?.end || end : '',
  }
}

function channels(hex: string): [number, number, number] {
  const color = Number.parseInt(hex.slice(1), 16)
  return [(color >> 16) / 255, ((color >> 8) & 255) / 255, (color & 255) / 255]
}

function accentTone(hex: string) {
  const [red, green, blue] = channels(hex)
  const brightest = Math.max(red, green, blue)
  const darkest = Math.min(red, green, blue)
  const delta = brightest - darkest
  if (delta === 0) return { hue: '0.00000', chroma: '0.00000' }
  const sector = brightest === red ? (green - blue) / delta
    : brightest === green ? 2 + (blue - red) / delta : 4 + (red - green) / delta
  return {
    hue: ((sector * 60 + 360) % 360).toFixed(5),
    chroma: (delta / (1 - Math.abs(brightest + darkest - 1))).toFixed(5),
  }
}

function luminance(rgb: number[]) {
  const linear = rgb.map(value => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]
}

// Shade links only when necessary. Test stepped sRGB values as actually emitted.
function readableLink(hex: string, background: number[], toward: 0 | 1): string {
  const rgb = channels(hex)
  const back = luminance(background)
  for (let percent = 0; percent <= 100; percent++) {
    const mix = percent / 100
    const candidate = rgb.map(channel => Math.round((channel + (toward - channel) * mix) * 255))
    const front = luminance(candidate.map(channel => channel / 255))
    if ((toward ? front >= back : front <= back) && (Math.max(front, back) + 0.05) / (Math.min(front, back) + 0.05) >= 4.5) {
      return percent === 0 ? hex : '#' + candidate.map(channel => channel.toString(16).padStart(2, '0')).join('').toUpperCase()
    }
  }
  return toward ? '#fff' : '#000'
}

function solidForeground(color: string) {
  return (luminance(channels(color)) + 0.05) / 0.05 >= 4.5 ? '#000' : '#fff'
}

function gradientWithWhiteText(start: string, end: string) {
  // sRGB interpolation has a convex luminance curve. The brightest end
  // bounds the contrast of white text along the entire gradient.
  const endpoints = [channels(start), channels(end)]
  let scrim = 0
  while (endpoints.some(rgb => 1.05 / (luminance(rgb.map(channel => channel * (1 - scrim / 100))) + 0.05) < 4.5)) {
    scrim++
  }
  const gradient = `linear-gradient(135deg in srgb, ${start}, ${end})`
  if (scrim === 0) return gradient
  const shade = `rgb(0 0 0 / ${scrim}%)`
  return `linear-gradient(${shade}, ${shade}), ${gradient}`
}

export function primaryFillStyle(project: ProjectAppearance): Record<string, string> {
  const { fill, start, end } = project
  if (fill === 'palette' || !validHexColor(start)) return {}

  if (fill === 'solid') {
    return {
      '--flint-custom-fill': `linear-gradient(${start}, ${start})`,
      '--flint-custom-foreground': solidForeground(start),
    }
  }

  if (!validHexColor(end)) return {}

  return {
    '--flint-custom-fill': gradientWithWhiteText(start, end),
    '--flint-custom-foreground': '#fff',
  }
}

export function appearanceStyle(project: ProjectAppearance): Record<string, string> {
  const style = primaryFillStyle(project)
  const firstStop = style['--flint-custom-fill'] ? project.start : ''
  for (const mode of appearanceModes) {
    const { accent, link, background } = project[mode] ?? {}
    if (accent && validHexColor(accent)) {
      style[`--flint-custom-accent-${mode}`] = accent
      const ink = solidForeground(accent)
      style[`--flint-custom-accent-ink-${mode}`] = ink
      style[`--flint-custom-accent-shade-${mode}`] = ink === '#000' ? '#fff' : '#000'
      const { hue, chroma } = accentTone(accent)
      style[`--flint-custom-hue-${mode}`] = hue
      style[`--flint-custom-chroma-${mode}`] = chroma
    }
    const linkSeed = link && validHexColor(link) ? link : firstStop
    if (linkSeed) {
      // Bounds include the brightest dark hover background, not just cards.
      const surface = channels(mode === 'dark' ? '#4E4E4E' : '#E4E4E4')
      style[`--flint-custom-link-${mode}`] = readableLink(linkSeed, surface, mode === 'dark' ? 1 : 0)
    }
    if (!background || background.fill === 'palette' || !validHexColor(background.start)) continue
    const { fill, start, end } = background
    if (fill === 'gradient' && !validHexColor(end)) continue
    style[`--flint-custom-canvas-${mode}`] = start
    if (fill === 'solid') {
      const ink = solidForeground(start)
      style[`--flint-custom-page-ink-${mode}`] = ink
      if (linkSeed) style[`--flint-custom-page-link-${mode}`] = readableLink(linkSeed, channels(start), ink === '#fff' ? 1 : 0)
      continue
    }
    const endChannels = channels(end)
    const minimum = channels(start).map((channel, index) => Math.min(channel, endChannels[index]!))
    const blackText = (luminance(minimum) + 0.05) / 0.05 >= 4.5
    style[`--flint-custom-image-${mode}`] = blackText
      ? `linear-gradient(135deg in srgb, ${start}, ${end})`
      : gradientWithWhiteText(start, end)
    style[`--flint-custom-page-ink-${mode}`] = blackText ? '#000' : '#fff'
    if (linkSeed) {
      // White ink is chosen after the dark scrim; the original brightest stop
      // is a conservative bound, so a white fallback remains safe.
      const brightest = luminance(channels(start)) >= luminance(endChannels) ? channels(start) : endChannels
      style[`--flint-custom-page-link-${mode}`] = readableLink(linkSeed, blackText ? minimum : brightest, blackText ? 0 : 1)
    }
  }
  return style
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
let themeTokens: Record<string, string> = {}

function announce(patch: Partial<AppearanceState>) {
  state = { ...state, ...patch }
  if (typeof document !== 'undefined') {
    const html = document.documentElement
    html.dataset.palette = state.project.palette
    html.dataset.themeMode = state.mode
    const next = appearanceStyle(state.project)
    for (const token of Object.keys(themeTokens)) {
      if (!Object.hasOwn(next, token)) html.style.removeProperty(token)
    }
    for (const [token, value] of Object.entries(next)) html.style.setProperty(token, value)
    themeTokens = next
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
    const failure = (value?: unknown, details?: FailureDetails) => {
      const notice = readNotification(value) ?? feedbackMessage('Could not confirm the color mode change.')
      announce({ ...confirmedMode, savingMode: false, modeError: notice?.message ?? 'Could not save your color mode.' })
      notifyServer(notice, details)
    }
    try {
      const { response, data } = await requestJSON<typeof confirmedMode>(
        url, 'POST', { mode },
      )
      if (!response.ok || !data.mode || !Object.hasOwn(modes, data.mode) || !data.modeRevision || !/^\d+$/.test(data.modeRevision)) {
        failure(response.ok || response.status >= 500 ? undefined : data.notification ?? rejectionNotice(response.status), data)
        return
      }
      if (BigInt(data.modeRevision) >= BigInt(confirmedMode.modeRevision)) {
        confirmedMode = { mode: data.mode, modeRevision: data.modeRevision }
      }
      announce({ ...confirmedMode, savingMode: false })
    } catch {
      failure()
    }
  },
}

type ModeColorField = `${PreviewMode}.${'accent' | 'link' | 'background.start' | 'background.end'}`
type ColorField = 'start' | 'end' | ModeColorField
type ProjectField = keyof ProjectAppearance | ColorField | `${PreviewMode}.background.fill`

export function appearanceErrorTarget(errors: ProjectState['errors'], id: string) {
  const key = Object.keys(errors)[0]
  if (!key) return undefined
  const mode = appearanceModes.find(candidate => key.startsWith(candidate + '.'))
  const field = mode ? key.slice(mode.length + 1).replaceAll('.', '-') : key
  return { mode, id: id + '-' + field }
}

function invalidProjectColors(draft: ProjectAppearance): Partial<Record<ColorField, boolean>> {
  const invalid: Partial<Record<ColorField, boolean>> = {
    start: draft.fill !== 'palette' && !validHexColor(draft.start),
    end: draft.fill === 'gradient' && !validHexColor(draft.end),
  }
  for (const mode of appearanceModes) {
    const settings = draft[mode]
    if (!settings) continue
    const { accent, link, background } = settings
    if (accent) invalid[`${mode}.accent`] = !validHexColor(accent)
    if (link) invalid[`${mode}.link`] = !validHexColor(link)
    if (background && background.fill !== 'palette') {
      invalid[`${mode}.background.start`] = !validHexColor(background.start)
      invalid[`${mode}.background.end`] = background.fill === 'gradient' && !validHexColor(background.end)
    }
  }
  return invalid
}

function modeChanged(draft?: ModeAppearance, saved?: ModeAppearance) {
  const { accent = '', link = '', background } = draft ?? {}
  const reference = saved?.background
  const fill = background?.fill ?? 'palette'
  return accent.toUpperCase() !== (saved?.accent ?? '').toUpperCase()
    || link.toUpperCase() !== (saved?.link ?? '').toUpperCase()
    || fill !== (reference?.fill ?? 'palette')
    || (fill !== 'palette' && (background?.start ?? '').toUpperCase() !== (reference?.start ?? '').toUpperCase())
    || (fill === 'gradient' && (background?.end ?? '').toUpperCase() !== (reference?.end ?? '').toUpperCase())
}

type ProjectState = {
  draft: ProjectAppearance
  dirty: boolean
  invalidColors: Partial<Record<ColorField, boolean>>
  conflict?: ProjectAppearance
  busy: boolean
  unconfirmed?: boolean
  errors: Partial<Record<ProjectField, string>>
  errorCodes: Partial<Record<ProjectField, string>>
  errorParams: Partial<Record<ProjectField, Parameters>>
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
    if (state.busy || state.unconfirmed) return
    const draft = { ...state.draft, ...patch }
    const dirty = draft.palette !== saved.palette || draft.fill !== saved.fill
      || draft.start.toUpperCase() !== saved.start.toUpperCase() || draft.end.toUpperCase() !== saved.end.toUpperCase()
      || appearanceModes.some(mode => modeChanged(draft[mode], saved[mode]))
    show({ draft, dirty, invalidColors: invalidProjectColors(draft), errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '', error: false })
  }

  async function submit(useFreshRevision = false) {
    if (state.busy || state.unconfirmed || Object.values(state.invalidColors).some(Boolean)) return
    if (state.conflict ? !useFreshRevision : !state.dirty) return
    const revision = useFreshRevision ? state.conflict?.revision : state.draft.revision
    show({ busy: true, errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '', error: false })
    const unconfirmed = (details: FailureDetails = {}) => {
      const fallback = 'Could not confirm the save. Check the current project appearance before retrying.'
      const notice = feedbackMessage(fallback)
      show({ message: notice?.message ?? fallback, conflict: undefined, error: true, unconfirmed: true })
      notifyServer(notice, details)
    }
    try {
      const { response, data } = await requestJSON<{
        project: ProjectAppearance
        errors: ProjectState['errors']
        errorCodes: ProjectState['errorCodes']
        errorParams: ProjectState['errorParams']
        code: string
        message: string
      }>(appearanceURL, 'PATCH', { ...state.draft, light: state.draft.light ?? {}, dark: state.draft.dark ?? {}, revision })
      if (response.ok && data.project) {
        currentAppearance.setProject(data.project)
        saved = data.project
        show({ draft: { ...saved }, dirty: false, invalidColors: {}, conflict: undefined, message: readNotification(data.notification)?.message ?? '' })
        notifyServer(data.notification)
      } else if (response.ok || response.status >= 500) {
        unconfirmed({ requestId: data.requestId, diagnostic: data.diagnostic })
      } else if (response.status === 409 && data.project) {
        currentAppearance.setProject(data.project)
        show({ conflict: data.project, message: data.message ?? 'Project appearance changed.', code: data.code, error: true })
        notifyServer(data.notification)
      } else {
        show({
          errors: data.errors ?? {},
          errorCodes: data.errorCodes ?? {},
          errorParams: data.errorParams ?? {},
          code: data.code,
          message: data.message ?? 'Could not save project appearance.',
          error: true,
        })
        notifyServer(readNotification(data.notification) ?? rejectionNotice(response.status), data)
      }
    } catch {
      unconfirmed()
    } finally {
      show({ busy: false })
    }
  }

  function discard() {
    if (state.busy) return
    const project = currentAppearance.getState().project
    if (BigInt(project.revision) >= BigInt(saved.revision)) saved = project
    show({ draft: { ...saved }, dirty: false, invalidColors: {}, conflict: undefined, unconfirmed: false, errors: {}, errorCodes: {}, errorParams: {}, code: undefined, message: '', error: false })
  }

  async function confirmDraftChange(title: string, label: string) {
    const draftState = state
    if (state.busy) return false
    if (!state.dirty) return true
    const language = currentLocale.getState().language
    const confirmed = await confirmAction({
      title: translate(language, title),
      confirmLabel: translate(language, label),
      danger: true,
    })
    return confirmed && state === draftState
  }

  return {
    set,
    setMode(mode: PreviewMode, patch: Partial<ModeAppearance>) {
      set({ [mode]: { ...state.draft[mode], ...patch } })
    },
    submit,
    receive(project: ProjectAppearance) {
      if (state.dirty || state.busy || state.conflict || BigInt(project.revision) <= BigInt(saved.revision)) return
      saved = project
      show({ draft: { ...saved }, message: '', error: false })
    },
    discard,
    async discardChanges() {
      if (!state.unconfirmed && await confirmDraftChange('Discard unsaved changes?', 'Discard changes')) discard()
    },
    async reset(mode?: PreviewMode) {
      const title = mode ? 'Reset colors for this mode' : 'Reset appearance'
      if (state.unconfirmed || !await confirmDraftChange('Discard unsaved changes?', title)) return
      if (mode) {
        set({ [mode]: { accent: '', link: '', background: selectBackground(state.draft, mode, 'palette') } })
      } else {
        set({ light: {}, dark: {}, palette: 'flint', fill: 'palette', start: '', end: '' })
      }
    },
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
  }
}

export type ProjectEditor = ReturnType<typeof createProjectEditor>
