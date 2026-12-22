import type { ReactNode } from 'react'
import type { FieldGroup as Group } from '../shared/presentation.ts'
import type { FormEditor } from '../shared/repeater.ts'
import { InlineSection } from './InlineSection.tsx'

export function FieldGroup({ group, children, editor }: { group: Group, children: ReactNode, editor?: FormEditor }) {
  const reveal = !!group.controls?.conflict || group.controls?.error
  const hidden = !reveal && group.fields.every(field => field.concealed)
  if (group.inline && editor && group.controls && !hidden) {
    const { key, section, dirty, busy, saving, conflict, error } = group.controls
    return <InlineSection title={group.title ?? ''} fields={group.fields.filter(field => !field.concealed)}
      section={section} dirty={dirty} busy={busy} saving={saving} conflict={!!conflict} failed={error}
      cancel={() => editor.cancelSection(key)} save={() => void editor.saveSection(key)} change={editor.set}>
      {children}
    </InlineSection>
  }
  if (group.collapsible) {
    return <details className="flint-field-group" hidden={hidden} open={reveal || !group.collapsed}>
      <summary data-flint-tooltip={group.tooltip}>{group.title}</summary>
      {children}
    </details>
  }
  return <div className="flint-field-group" hidden={hidden}>
    {group.title && <h3 data-flint-tooltip={group.tooltip} tabIndex={group.tooltip ? 0 : undefined}>{group.title}</h3>}
    {children}
  </div>
}
