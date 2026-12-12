import type { ReactNode } from 'react'
import type { FieldGroup as Group } from '../shared/presentation.ts'

export function FieldGroup({ group, children }: { group: Group, children: ReactNode }) {
  const hidden = group.fields.every(field => field.concealed)
  if (group.collapsible) {
    return <details className="flint-field-group" hidden={hidden} open={!group.collapsed}>
      <summary>{group.title}</summary>
      {children}
    </details>
  }
  return <div className="flint-field-group" hidden={hidden}>
    {group.title && <h3>{group.title}</h3>}
    {children}
  </div>
}
