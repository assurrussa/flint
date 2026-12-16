import { useState } from 'react'
import type { GridLayout, GridSort } from '../datagrid/contract.ts'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import type { ShellProps } from '../shared/contracts.ts'
import { confirmGalleryReset, galleryDraft, galleryGrid, galleryLayout, galleryNotification, saveGalleryLayout } from '../shared/gallery.ts'
import '../shared/gallery.css'
import '../shared/list.css'
import { useLocale } from './locale.ts'
import type { GalleryRoutes } from '../shared/galleryCommand.ts'
import { GalleryCommand } from './GalleryCommand.tsx'
import { Button, Drawer } from './primitives.tsx'
import { GallerySection } from './GallerySection.tsx'
import { Shell } from './Shell.tsx'
import { HtmlEditor } from './HtmlEditor.tsx'
import { RichTextField } from './RichTextField.tsx'

export function GalleryPage(props: ShellProps & { galleryCommand?: GalleryRoutes, galleryGridKey?: string }) {
  const { t } = useLocale()
  const [generation, resetSections] = useState(0)
  const [quantity, setQuantity] = useState(24)
  const [draft, setDraft] = useState(() => galleryDraft(t))
  const [sort, setSort] = useState<GridSort>()
  const [display, setDisplay] = useState('records')
  const [drawer, setDrawer] = useState(false)
  const grid = galleryGrid(t, sort, quantity)
  const [current, setCurrent] = useState(() => galleryLayout(props))
  const table = galleryLayout(props, current)
  if (table !== current) setCurrent(table)
  const setLayout = (layout: GridLayout) => setCurrent({ ...table, layout, dirty: true })
  const canPersist = !!(props.workspace?.url && props.galleryGridKey)
  const [saving, setSaving] = useState(false)
  async function saveLayout() {
    if (saving) return
    setSaving(true)
    try {
      if (await saveGalleryLayout(table, t)) setCurrent(next => next === table ? { ...next, dirty: false } : next)
    } finally { setSaving(false) }
  }
  async function reset(trigger: EventTarget) {
    if (!await confirmGalleryReset(t, trigger)) return
    resetSections(value => value + 1)
    setDraft(galleryDraft(t))
    setQuantity(24)
    setSort(undefined)
    setLayout({})
    setDisplay('records')
    setDrawer(false)
  }
  return <Shell {...props} title={t('Component gallery')}>
    <header className="flint-heading"><h1>{t('Component gallery')}</h1></header>
    <div className="flint-gallery">
      <section className="flint-panel flint-section">
        <h2>{t('Controls')}</h2>
        <p className="flint-field-hint">{t(canPersist ? 'Only the table layout can be saved.' : 'Changes to the examples stay on this page.')}</p>
        <div className="flint-gallery-buttons">
          <button type="button" className="flint-button" onClick={() => galleryNotification(t)}>{t('Show notification')}</button>
          <button type="button" className="flint-button flint-button-secondary" onClick={event => void reset(event.currentTarget)}>{t('Reset example')}</button>
          <button type="button" className="flint-button" disabled>{t('Disabled')}</button>
        </div>
        <div className="flint-field">
          <label htmlFor="gallery-product">{t('Product')}</label>
          <input id="gallery-product" value={draft.title} onChange={event => setDraft({ ...draft, title: event.target.value })} />
        </div>
        <div className="flint-field">
          <label htmlFor="gallery-sku">SKU</label>
          <input id="gallery-sku" readOnly aria-invalid="true" aria-describedby="gallery-error" value="" />
          <p className="flint-field-error" id="gallery-error">{t('This field is required.')}</p>
        </div>
      </section>
      <section className="flint-gallery-table flint-list flint-panel flint-section">
        <h2>{t('Data table')}</h2>
        <div className="flint-gallery-buttons">
          <label htmlFor="gallery-display">{t('Table state')}</label>
          <select id="gallery-display" value={display} onChange={e => setDisplay(e.target.value)}>
            <option value="records">{t('Records')}</option>
            <option value="empty">{t('Empty table')}</option>
            <option value="loading">{t('Loading…')}</option>
            <option value="error">{t('Server error')}</option>
          </select>
          {canPersist && <Button variant="secondary" disabled={saving} onClick={saveLayout}>{t('Save table layout')}</Button>}
          <Button variant="secondary" onClick={() => setDrawer(true)}>{t('View details')}</Button>
        </div>
        <Drawer open={drawer} title={t('Product details')} onClose={() => setDrawer(false)}
          actions={<Button onClick={() => setDrawer(false)}>{t('Done')}</Button>}>
          <p>{t('Desk lamp')} · LT-002</p>
          <p>{t('In stock')} · {quantity}</p>
        </Drawer>
        {display === 'loading' ? <div role="status" aria-busy="true">{t('Loading…')}</div> :
          display === 'error' ? <div role="alert">
            <p>{t('Could not load the sample table.')}</p>
            <Button onClick={() => setDisplay('records')}>{t('Retry')}</Button>
          </div> :
          <DataGrid {...grid} rows={display === 'empty' ? [] : grid.rows} sort={sort} onSort={setSort} layout={table.layout} onLayoutChange={setLayout}
          resizeLabel={column => t('Resize {name}', { name: column.label })} label={t('Data table')} emptyLabel={t('No records found.')} />}
      </section>
      <section className="flint-panel flint-section">
        <h2>HTML</h2>
        <HtmlEditor id="gallery-html" label="HTML" value={draft.html} change={html => setDraft(current => ({ ...current, html }))} />
      </section>
      <section className="flint-panel flint-section">
        <h2>{t('Formatted text')}</h2>
        <label className="flint-sr-only" id="gallery-body-label" htmlFor="gallery-body">{t('Formatted text')}</label>
        <RichTextField id="gallery-body" value={draft.body} required={false} disabled={false}
          change={body => setDraft(current => ({ ...current, body }))} />
      </section>
      <GallerySection key={'contact-' + generation} name="gallery-contact" label={t('Contact details')} initial={t('Reception')} />
      <GallerySection key={'delivery-' + generation} name="gallery-delivery" label={t('Delivery instructions')} initial={t('Main entrance')} />
      {props.galleryCommand && <GalleryCommand key={generation} routes={props.galleryCommand} apply={setQuantity} />}
    </div>
  </Shell>
}
