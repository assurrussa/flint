import type { Background, PreviewMode, ProjectAppearance } from './appearance.ts'
import type { ShellProps } from './contracts.ts'
import { readWorkspace, saveWorkspace, workspaceRevision } from './workspace.ts'

export const displayChoices = {
  textSize: { small: 'Small', standard: 'Standard', large: 'Large' },
  density: { compact: 'Compact', standard: 'Standard', spacious: 'Spacious' },
}
export const designChoices = {
  font: { system: 'System font', humanist: 'Humanist', classic: 'Classic serif', mono: 'Monospace' },
  radius: { square: 'Square', soft: 'Soft', round: 'Rounded' },
  ...displayChoices,
}
export const designLabels = {
  textSize: 'Text size', density: 'Interface density', font: 'Typeface', radius: 'Corner style',
}
export const surfaces = { sidebar: 'Sidebar background', header: 'Header background' }
export type Surface = keyof typeof surfaces
export type Display = { [K in keyof typeof displayChoices]?: keyof (typeof displayChoices)[K] }
export type Design = { [K in keyof typeof designChoices]?: keyof (typeof designChoices)[K] }
  & { gradientSpeed?: 'slow' | 'fast' | 'static' }
  & Partial<Record<PreviewMode, Partial<Record<Surface, Background>>>>

export const presets: { name: string, settings: Partial<ProjectAppearance> }[] = [
  { name: 'Flint default', settings: { palette: 'flint', design: {} } },
  { name: 'Compact graphite', settings: { palette: 'graphite', design: { density: 'compact', radius: 'square', font: 'system' } } },
  { name: 'Ocean breeze', settings: { palette: 'ocean', design: { density: 'standard', radius: 'round', font: 'humanist',
    light: { header: { fill: 'gradient', start: '#38BDF8', end: '#818CF8', intensity: 10 } },
    dark: { sidebar: { fill: 'gradient', start: '#075985', end: '#312E81', intensity: 35 } } } } },
]

const fonts = {
  system: 'system-ui, sans-serif', humanist: 'Optima, Candara, Calibri, sans-serif',
  classic: 'Georgia, "Times New Roman", serif', mono: 'ui-monospace, Consolas, monospace',
}
const sizes = { small: '13px', standard: '14px', large: '16px' }
const radii = { square: '2px', soft: '7px', round: '13px' }
const densityValues = {
  compact: ['.35rem', '.5rem', 'max(30px, 2.1rem)'],
  standard: ['.5rem', '.7rem', 'max(34px, 2.4rem)'],
  spacious: ['.8rem', '1rem', 'max(40px, 2.8rem)'],
}

export function displayStyle(options: Design = {}, level: 'project' | 'personal' = 'project') {
  const tokens: Record<string, string> = {}
  const prefix = '--flint-' + level + '-'
  if (options.font) tokens[prefix + 'font'] = fonts[options.font]
  if (options.radius) tokens[prefix + 'radius'] = radii[options.radius]
  if (options.textSize) tokens[prefix + 'size'] = sizes[options.textSize]
  if (options.density) {
    const [padding, gap, height] = densityValues[options.density]
    tokens[prefix + 'padding'] = padding
    tokens[prefix + 'nav'] = { compact: '.15rem', standard: '.3rem', spacious: '.65rem' }[options.density]
    tokens[prefix + 'gap'] = gap
    tokens[prefix + 'height'] = height
  }
  return tokens
}

// Inertia can restore an older snapshot after a successful save. Keep the
// value and its revision together, scoped to the currently displayed account.
type Page = Pick<ShellProps, 'workspace'>
let current: Page = {}
const listeners = new Set<() => void>()

function sameScope(a: Page, b: Page) {
  return a.workspace === b.workspace || (!!a.workspace?.scope && a.workspace.scope === b.workspace?.scope &&
    a.workspace.url === b.workspace.url)
}

function latest(page: Page) {
  return sameScope(current, page) && workspaceRevision(current, 'display') > workspaceRevision(page, 'display')
    ? current : page
}

export function readDisplay(props: ShellProps) {
  return readWorkspace<Display>(latest(props), 'display') ?? {}
}

export function watchDisplay(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function receiveDisplay({ workspace }: ShellProps) {
  current = latest({ workspace })
  const next = displayStyle(readWorkspace<Display>(current, 'display'), 'personal')
  for (const key of ['size', 'padding', 'gap', 'height', 'nav']) {
    const token = '--flint-personal-' + key
    document.documentElement.style.setProperty(token, next[token] ?? '')
  }
  listeners.forEach(listener => listener())
}

export async function saveDisplay({ workspace }: ShellProps, value: Display) {
  const page = latest({ workspace })
  await saveWorkspace(page, 'display', value)
  if (sameScope(page, current)) receiveDisplay(page)
}
