import { useState, type ReactNode } from 'react'
import type { Field, FormLayout } from '../shared/contracts.ts'
import { arrangeFields, moveTab, type FieldGroup as Group } from '../shared/presentation.ts'
import { FieldGroup } from './FieldGroup.tsx'
import { useLocale } from './locale.ts'

export function DetailLayout({ layout, fields, children }: {
  layout?: FormLayout
  fields: Field[]
  children: (group: Group) => ReactNode
}) {
  const { language, t } = useLocale()
  const sections = arrangeFields(fields, language, layout)
  const [selected, select] = useState(sections[0]!.key)
  const active = sections.find(section => section.key === selected) ?? sections[0]!
  const tabs = sections.length > 1
  if (!layout) return children(active.groups[0]!)
  return <>
    {tabs && <div role="tablist" aria-label={t('Form sections')} className="flint-form-tabs"
      onKeyDown={event => moveTab(event.nativeEvent, select)}>
      {sections.map((section, i) => <button key={section.key} type="button" role="tab" id={'flint-detail-tab-' + i}
        aria-controls="flint-detail-section" aria-selected={section === active} tabIndex={section === active ? 0 : -1}
        value={section.key} onClick={() => select(section.key)}>{section.label}</button>)}
    </div>}
    <div key={active.key} id="flint-detail-section" role={tabs ? 'tabpanel' : undefined}
      aria-labelledby={tabs ? 'flint-detail-tab-' + sections.indexOf(active) : undefined}>
      {active.groups.map((group, n) => <FieldGroup group={group} key={n}>{children(group)}</FieldGroup>)}
    </div>
  </>
}
