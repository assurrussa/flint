import { SectionEditor, type SectionRequest } from '@assurrussa/flint-react'

export default function Example() {
  const section = { key: 'delivery', saveUrl: '', snapshot: '1', values: { note: 'Reception' } }
  const fields = [{ key: 'note', label: 'Delivery note' }]
  async function save({ values, version }: SectionRequest) {
    const note = String(values.note).trim()
    if (!note) return { status: 422, data: { errors: { note: 'Enter a note.' } } }
    return { status: 200, data: { values: { note }, version: String(Number(version) + 1) } }
  }
  return <SectionEditor section={section} fields={fields} save={save} />
}
