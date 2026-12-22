import { useState, type ReactNode } from 'react'
import type { Field, FormLayout } from '../shared/contracts.ts'
import { arrangeFields, moveTab, watchFormTabs, type FieldGroup as Group } from '../shared/presentation.ts'
import { RelationPanel, RelationTabs, useRelations } from './RelationTable.tsx'
import { FieldGroup } from './FieldGroup.tsx'
import { useLocale } from './locale.ts'
import { historyTab } from '../shared/history.ts'
import { HistoryPanel } from './HistoryPanel.tsx'

export function DetailLayout({ layout, fields, relationsUrl, historyUrl, refreshRecord, children }: {
  layout?: FormLayout
  relationsUrl?: string
  historyUrl?: string
  refreshRecord: () => void
  fields: Field[]
  children: (group: Group) => ReactNode
}) {
  const { language, t } = useLocale()
  const sections = arrangeFields(fields, language, layout)
  const [selected, select] = useState(sections[0]!.key)
  const active = sections.find(section => section.key === selected) ?? sections[0]!
  const manages = useRelations(relationsUrl)
  const relation = manages.relations.find(tab => tab.key === selected)
  const history = !!historyUrl && selected === historyTab
  const tabs = sections.length > 1 || manages.relations.length > 0 || !!historyUrl
  if (!layout && !tabs && !manages.failed) return children(active.groups[0]!)
  return <>
    {tabs && <div ref={watchFormTabs} role="tablist" aria-label={t('Form sections')} className="flint-form-tabs"
      onKeyDown={event => moveTab(event.nativeEvent, select)}>
      {sections.map((section, i) => <button key={section.key} type="button" role="tab" data-flint-tooltip={section.tooltip} id={'flint-detail-tab-' + i}
        aria-controls="flint-detail-section" aria-selected={!relation && !history && section === active} tabIndex={!relation && !history && section === active ? 0 : -1}
        value={section.key} onClick={() => select(section.key)}>{section.label}</button>)}
      <RelationTabs relations={manages.relations} selected={selected} select={select} />
      {historyUrl && <button type="button" role="tab" id="flint-history-tab" value={historyTab} aria-controls="flint-history"
        aria-selected={history} tabIndex={history ? 0 : -1} onClick={() => select(historyTab)}>{t('History')}</button>}
    </div>}
    {historyUrl && <div id="flint-history" role="tabpanel" hidden={!history} aria-labelledby="flint-history-tab">
      {history && <HistoryPanel key={historyUrl + language} url={historyUrl} refresh={refreshRecord} />}
    </div>}
    {manages.failed && <button type="button" className="flint-button flint-button-secondary" onClick={manages.refresh}>{t('Reload records')}</button>}
    {manages.relations.map(tab => <RelationPanel key={tab.url} tab={tab} active={tab === relation} refresh={manages.refresh} />)}
    <div hidden={!!relation || history} key={active.key} id="flint-detail-section" role={tabs ? 'tabpanel' : undefined}
      aria-labelledby={tabs ? 'flint-detail-tab-' + sections.indexOf(active) : undefined}>
      {active.groups.map((group, n) => <FieldGroup group={group} key={n}>{children(group)}</FieldGroup>)}
    </div>
  </>
}
