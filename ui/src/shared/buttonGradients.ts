import { selectFill, type ProjectAppearance } from './appearance.ts'

export const gradientSpeeds = { slow: 'Smooth', fast: 'Fast', static: 'Static' } as const
export type GradientSpeed = keyof typeof gradientSpeeds

const presets = [
  { name: 'Crimson Glow', start: '#BE123C', end: '#E11D48' },
  { name: 'Editorial Dual', start: '#BE123C', end: '#0F766E' },
  { name: 'Emerald Teal', start: '#0F766E', end: '#15803D' },
  { name: 'Ink & Crimson', start: '#475569', end: '#BE123C' },
]

// Presets are shortcuts to the same two editable stops. Matching the actual
// colors also keeps the selection correct after a reload or manual edit.
export function gradientControls(draft: ProjectAppearance) {
  const speed = draft.fill === 'gradient' ? draft.design?.gradientSpeed ?? 'static' : 'static'
  return {
    speed,
    animated: speed !== 'static',
    choices: presets.map(({ name, start, end }) => ({
      name,
      selected: draft.fill === 'gradient' && draft.start.toUpperCase() === start && draft.end.toUpperCase() === end,
      backgroundImage: `linear-gradient(90deg in srgb, ${start}, ${end})`,
      patch: { fill: 'gradient' as const, start, end, design: { ...draft.design, gradientSpeed: draft.design?.gradientSpeed ?? 'slow' } },
    })),
  }
}

export function selectSpeed(draft: ProjectAppearance, gradientSpeed: GradientSpeed) {
  if (draft.fill !== 'gradient' && gradientSpeed === 'static') return {}
  return {
    ...(draft.fill === 'gradient' ? {} : selectFill(draft, 'gradient')),
    design: { ...draft.design, gradientSpeed },
  }
}
