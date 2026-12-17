import { useState } from 'react'
import {
  BatchEditor,
  Checkbox,
  PageHeader,
  Panel,
  panelRequest,
  type BatchEditDescriptor,
  type BatchEditRowMeta,
} from '@assurrussa/flint-react'

interface PriceDeskData {
  rows: BatchEditRowMeta[]
  batchEdit: BatchEditDescriptor | null
  refreshUrl: string
}

export default function PriceDesk({ title, data }: { title: string; data: PriceDeskData }) {
  const [desk, setDesk] = useState(data)
  const [selectedIds, setSelectedIds] = useState<string[]>([])

  async function refreshPage() {
    const res = await panelRequest<PriceDeskData>(desk.refreshUrl)
    if (!res.response.ok || !res.data) throw new Error('Refresh failed')
    setDesk(res.data)
    return res.data.batchEdit
  }

  return (
    <div data-price-desk="">
      <PageHeader title={title} />
      <Panel>
        <div className="flint-actions" style={{ marginBottom: '0.75rem' }}>
          {desk.rows.map(row => (
            <Checkbox key={row.id} checked={selectedIds.includes(row.id)} onChange={event => {
              const checked = event.target.checked
              setSelectedIds(prev => checked ? [...prev, row.id] : prev.filter(id => id !== row.id))
            }}>
              {row.label ?? `#${row.id}`}
            </Checkbox>
          ))}
        </div>
        <BatchEditor
          edit={desk.batchEdit}
          rows={desk.rows}
          selectedIds={selectedIds}
          onRefresh={refreshPage}
        />
      </Panel>
    </div>
  )
}
