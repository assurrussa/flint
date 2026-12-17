import { useState } from 'react'
import { PageHeader, Panel, SectionEditor, type PageProps, type SectionDescriptor, type SectionForm } from '@assurrussa/flint-react'
import { DataGrid } from '@assurrussa/flint-react/datagrid'
import { columns, updateRows, type Desk } from '../desk'

export default function CatalogDesk({ page, data }: PageProps<Desk<SectionForm>>) {
  const [rows, setRows] = useState(data.rows)
  const { sections } = data
  function syncRow(section: SectionDescriptor) {
    if (sections) setRows(current => updateRows(current, sections.general.targetKey, section.values))
  }

  return <>
    <PageHeader title={page.title} />
    <div className="catalog-desk">
      <Panel><DataGrid label="Catalog" columns={columns} rows={rows} emptyLabel="No products" /></Panel>
      {sections && <>
        <SectionEditor section={sections.general} saveLabel="Save details"
          onSaved={syncRow} onRebased={syncRow} />
        <SectionEditor section={sections.pricing} saveLabel="Save price" />
      </>}
    </div>
  </>
}
