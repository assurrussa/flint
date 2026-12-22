import { resolveIcon, type IconName } from '../shared/icons.ts'

export function Icon({ name }: { name: IconName }) {
  const icon = resolveIcon(name)
  return (
    <svg viewBox={icon.viewBox} width="20" height="20" fill="none" stroke="currentColor"
         strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      {icon.paths.map((d, i) => <path key={i} d={d} />)}
    </svg>
  )
}
