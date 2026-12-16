import { useState } from 'react'
import {
  BatchEditor,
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
            <label key={row.id} style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
              <input
                type="checkbox"
                checked={selectedIds.includes(row.id)}
                onChange={event => {
                  setSelectedIds(prev => event.target.checked
                    ? [...prev, row.id]
                    : prev.filter(id => id !== row.id))
                }}
              />
              {row.label ?? `#${row.id}`}
            </label>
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
