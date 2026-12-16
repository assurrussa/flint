import { useState } from 'react'
import { Link } from '@inertiajs/react'
import {
  Button, PageHeader, Panel, SectionEditor, notify, panelRequest, readGridWorkspace, saveGridWorkspace,
  useCommandEditor, useDraftGuard, type PageProps, type SectionDescriptor,
} from '@assurrussa/flint-react'
import { DataGrid, type GridLayout } from '@assurrussa/flint-react/datagrid'
import { columns, publication, sections, updateSession, type TrainingData } from './trainingSchedule'

export default function TrainingDesk({ data, page, workspace }: PageProps<TrainingData<SectionDescriptor>>) {
  const { target, gridKey } = data
  const [source] = useState({ workspace })
  const [layout, setLayout] = useState<GridLayout>(() => readGridWorkspace(source, gridKey)?.layout ?? {})
  const [rows, setRows] = useState(data.rows)
  const { state, preview, confirm, reset } = useCommandEditor({}, publication(panelRequest, target))
  useDraftGuard(state.busy || state.dirty)

  async function saveLayout() {
    try {
      await saveGridWorkspace(source, gridKey, { ...readGridWorkspace(source, gridKey), layout })
      notify({ type: 'success', message: 'Schedule layout saved.' })
    } catch (error) {
      notify({ type: 'error', message: String(error) })
    }
  }

  return <>
    <PageHeader title={page.title} />
    <Panel>
      <DataGrid label="Schedule" emptyLabel="No sessions" columns={columns} layout={layout} onLayoutChange={setLayout}
        rows={target && state.applied ? updateSession(rows, target.id, { status: 'Published' }) : rows}
        renderActions={row => <Link href={row.href}>Edit</Link>} />
      <Button variant="secondary" onClick={saveLayout}>Save schedule layout</Button>
    </Panel>
    {target && <>
      {sections.map(({ key, fields, save }) =>
        <SectionEditor key={key} section={{ ...target[key], targetKey: target.id }} fields={fields} saveLabel={save}
          onSaved={saved => setRows(previous => updateSession(previous, target.id, saved.values))} />)}
      <Panel>
        <h2>Publication</h2>
        {state.message && <p role="alert">{state.message}</p>}
        {state.applied ? <p role="status">Session published.</p> : state.confirmation ? <>
          <p>{state.confirmation.summary}</p>
          <div className="flint-actions">
            <Button onClick={() => void confirm()}>Confirm publication</Button>
            <Button variant="secondary" onClick={() => reset()}>Cancel</Button>
          </div>
        </> : <Button loading={state.busy} disabled={!state.canPreview} onClick={() => void preview()}>Preview publication</Button>}
      </Panel>
    </>}
  </>
}
