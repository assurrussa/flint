import { Link } from '@inertiajs/react'

import type { InfoProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function InfoPage({ info, ...shell }: InfoProps) {
  const { language } = useLocale()
  const { title, body, back } = info
  return (
    <Shell {...shell} title={title}>
      {back?.url && <Link href={back.url} className="flint-link-back">{localized(language, back.title, back.titles)}</Link>}
      <header className="flint-heading"><h1>{title}</h1></header>
      <section className="flint-panel flint-section"><p>{body}</p></section>
    </Shell>
  )
}
