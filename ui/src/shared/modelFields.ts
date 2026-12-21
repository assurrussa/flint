import type { Parameters } from './locale.ts'

interface FieldMapping {
  key: string
  kind: string
  model: string
  goField: string
  goType: string
  table?: string
  column?: string
  relation?: string
  target?: string
  source: string
  status: string
}

export interface ModelFieldsScreen {
  report: { ok: boolean, resource: string, model: string, fields: FieldMapping[] }
  choices: { key: string, url: string }[]
}

const sources: Record<string, string> = {
  identity: 'Primary key', revision: 'Revision field', 'soft-delete': 'Deletion timestamp',
  parent: 'Parent key', position: 'Row position',
  computed: 'Calculated value', stored: 'Stored calculation', related: 'Relationship',
}
const states: Record<string, string> = {
  found: 'Column found', missing: 'Column missing', virtual: 'Virtual field',
}

export function modelFieldsView(data: ModelFieldsScreen | undefined, t: (key: string, params?: Parameters) => string) {
  if (!data) return
  const { report, choices } = data
  const count = (status: string) => report.fields.filter(field => field.status === status).length
  return {
    model: report.model,
    choices, resource: report.resource,
    url: choices.find(c => c.key === report.resource)?.url,
    columns: ['Resource field', 'Go field', 'Storage', 'Model relation', 'Schema'].map(key => t(key)),
    checked: t('Checked columns: {count}', { count: count('found') + count('missing') }),
    missing: count('missing') ? t('Missing columns: {count}', { count: count('missing') }) : '',
    unknown: count('unverifiable') ? t('Unverified: {count}', { count: count('unverifiable') }) : '',
    rows: report.fields.map(f => ({
      key: f.key || t(sources[f.source] ?? 'Field'),
      kind: [f.kind, f.key && sources[f.source] ? t(sources[f.source]) : ''].filter(Boolean).join(' · '),
      name: f.model === report.model ? f.goField : f.model + '.' + f.goField,
      type: f.goType,
      table: f.table,
      column: f.column || t('No column'),
      relation: f.relation, target: f.target,
      label: t(states[f.status] ?? 'Cannot verify'),
      status: f.status,
    })),
  }
}
