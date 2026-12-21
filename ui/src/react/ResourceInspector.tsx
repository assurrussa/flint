import { useLayoutEffect, useState } from 'react'

import { preparationPath } from '../shared/icons.ts'
import type { ResourceInspection } from '../shared/inspector.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function ResourceInspector({ report, position }: { report: ResourceInspection, position: 'header' | 'footer' }) {
  const { t } = useLocale()
  const { preparation, table } = report
  const [open, setOpen] = useState(false)
  useLayoutEffect(() => setOpen(false), [report.source])

  if (position === 'header') return (
    <section className="flint-preparation" data-flint-diagnostic data-position="header"
      title={t('Page preparation')} aria-label={t('SQL Inspector overview')}>
      <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d={preparationPath} /></svg>
      <span className="flint-sr-only">{t('Page preparation')}</span>
      <span>Go{table.engine && ' + ' + table.engine}</span><b>{preparation}</b>
    </section>
  )
  return (
    <section className="flint-list-inspector" data-flint-diagnostic data-position="footer" aria-label={t('SQL Inspector details')}>
      <div className="flint-sql-stats">
        {!report.header && <span>{t('Page preparation')} <b>{preparation}</b></span>}
        <span className="flint-sql-time"><strong>SQL</strong> <b>{table.total}</b></span>
        {table.engine && <span className={report.header ? 'flint-sr-only' : undefined}>{table.engine}</span>}
        <span>{table.count}</span>
        <span>{table.counted}</span>
        {!!table.queries?.length && <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {t(open ? 'Hide queries' : 'Show queries')}<Icon name="down" />
        </button>}
      </div>
      {open && <ol>{table.queries?.map((query, index) => (
        <li key={index}>
          <div>
            <span>{query.label}</span>
            {query.slow && <strong>{t('Slow query')}</strong>}
            <b>{query.duration}</b>
          </div>
          <code>{query.pattern}</code>
        </li>
      ))}</ol>}
    </section>
  )
}
