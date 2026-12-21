import { createContext } from 'react'

import { inspectionView, type Inspection } from '../shared/inspector.ts'
import '../shared/inspector.css'
import { useLocale } from './locale.ts'

export const InlineInspection = createContext(false)

export function Inspector({ report, position }: { report: Inspection, position: 'header' | 'footer' }) {
  const { language, t } = useLocale()
  const view = inspectionView(report, position, language, t)
  return <section className="flint-inspector" aria-label={t(position === 'header' ? 'SQL Inspector overview' : 'SQL Inspector details')} data-flint-diagnostic data-position={position}>
    <div className="flint-inspector-line">
      <strong>{t('SQL Inspector')}</strong>
      {(position === 'header' || !report.header) && <span>{t('Page preparation')} <b>{view.preparation}</b></span>}
    </div>
    {view.tables.map((table, index) => <div className="flint-inspector-table" key={index}>
      <div className="flint-inspector-line">
        <small>{table.key}</small>
        {table.engine && <b>{table.engine}</b>}
        {table.total && <span>SQL <b>{table.total}</b></span>}
        {table.count && <span>{table.count}</span>}
        {table.counted && <span>{table.counted}</span>}
      </div>
      {table.queries?.map((q, i) => <details key={i}>
        <summary><span className="flint-inspector-action">
          <span>{q.label}</span>
          {q.slow && <strong>{t('Slow query')}</strong>}
          <b>{q.duration}</b>
        </span></summary>
        <code>{q.pattern}</code>
      </details>)}
    </div>)}
  </section>
}
