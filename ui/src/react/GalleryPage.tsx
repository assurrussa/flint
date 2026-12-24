import { useRef, useState } from 'react'
import type { GridLayout, GridSort } from '../datagrid/contract.ts'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import type { ShellProps } from '../shared/contracts.ts'
import { gallerySlugControl, galleryStructuredFields, gallerySummary, type GallerySlug } from '../shared/gallery.ts'
import { Rating } from './Rating.tsx'
import { ChoicePicker } from './ChoicePicker.tsx'
import type { ChoiceValue } from '../shared/choiceSearch.ts'
import { EditorField } from './EditorField.tsx'
import { Icon } from './Icon.tsx'
import { confirmGalleryReset, galleryDraft, galleryGrid, galleryLayout, galleryNotification, saveGalleryLayout } from '../shared/gallery.ts'
import '../shared/gallery.css'
import '../shared/list.css'
import { useLocale } from './locale.ts'
import type { GalleryRoutes } from '../shared/galleryCommand.ts'
import { galleryGuide, exampleLanguages, feedbackExamples } from '../shared/galleryGuide.ts'
import { Checkbox, IconButton, Input, Select, Tooltip } from './Controls.tsx'
import { GalleryCommand } from './GalleryCommand.tsx'
import { Alert, Badge, Button, Drawer, PageHeader, Panel, Tabs } from './primitives.tsx'
import { GallerySection } from './GallerySection.tsx'
import { Shell } from './Shell.tsx'
import { ComponentExamples } from './ComponentExamples.tsx'
import ShellExample from '../shared/examples/Shell.tsx'
import { HtmlEditor } from './HtmlEditor.tsx'
import { RichTextField } from './RichTextField.tsx'

export function GalleryPage(props: ShellProps & { galleryCommand?: GalleryRoutes, galleryGridKey?: string, gallerySlug?: GallerySlug, gallerySearch?: string, examplesOnly?: boolean }) {
  const { t, language } = useLocale()
  const sample = props.gallerySlug
  const [slug, setSlug] = useState(sample?.choices.title ?? '')
  const examples = galleryGuide(!!props.galleryCommand)
  const [showExamples, setShowExamples] = useState(false)
  const [selected, select] = useState('Button')
  const [fullPage, setFullPage] = useState(false)
  function previewPage(open: boolean) {
    setFullPage(open)
    requestAnimationFrame(() => document.querySelector<HTMLElement>(
      open ? '.flint-heading button' : '.flint-examples select',
    )?.focus())
  }
  const [rating, setRating] = useState('3')
  const [chosen, setChosen] = useState<ChoiceValue>(['info'])
  const [remote, setRemote] = useState<ChoiceValue>([])
  const [summary, setSummary] = useState('')
  const [brandColor, setBrandColor] = useState('#1d56b5')
  const [metaPairs, setMetaPairs] = useState<Record<string, string>>({ material: 'steel', finish: 'matte' })
  const [showLazyEditors, setShowLazyEditors] = useState(false)
  const [notes, setNotes] = useState('## Desk Lamp\n\n- Matte finish\n- **LED** dimmer')
  const [snippet, setSnippet] = useState('{\n  "currency": "USD",\n  "stock": 24\n}')
  const [strict, setStrict] = useState(false)
  const [counter, setCounter] = useState(true)
  const [tone, setTone] = useState('info')
  const [badge, setBadge] = useState(true)
  const options = feedbackExamples(t)
  const choices = options.map(({ key, label }) => ({ value: key, label }))
  const selectedTone = options.find(option => option.key === tone) ?? options[0]
  const [validate, setValidate] = useState(false)
  const [generation, resetSections] = useState(0)
  const [quantity, setQuantity] = useState(24)
  const [draft, setDraft] = useState(() => galleryDraft(t))
  const [sort, setSort] = useState<GridSort>()
  const [display, setDisplay] = useState('records')
  const displayControl = useRef<HTMLSelectElement>(null)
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
    setChosen(['info'])
    setRating('3')
    setRemote([])
    setSummary('')
    setBrandColor('#1d56b5')
    setMetaPairs({ material: 'steel', finish: 'matte' })
    setShowLazyEditors(false)
    setNotes('## Desk Lamp\n\n- Matte finish\n- **LED** dimmer')
    setSnippet('{\n  "currency": "USD",\n  "stock": 24\n}')
    setStrict(false)
    setCounter(true)
    setDraft(galleryDraft(t))
    setSlug(sample?.choices.title ?? '')
    setQuantity(24)
    setSort(undefined)
    setCurrent({ ...table, layout: {}, narrowMode: 'table', dirty: true })
    setDisplay('records')
    setTone('info')
    setBadge(true)
    setValidate(false)
    setDrawer(false)
  }
  if (fullPage) return <ShellExample shell={props} onBack={() => previewPage(false)} />
  return <Shell {...props} title={t('Component gallery')}>
    <PageHeader title={t('Component gallery')} />
    <nav className="flint-example-nav" aria-label={t('Component examples')}
      onClick={event => { if (event.target instanceof HTMLAnchorElement) setShowExamples(false) }}>
      <button type="button" className="flint-button flint-button-secondary" aria-expanded={showExamples}
        onClick={() => setShowExamples(!showExamples)}>
        {t('Component examples')} <Icon name="chevron" />
      </button>
      <a href="#gallery-components">{t('Explore components')}</a>
      {examples.map(item => <a key={item.target} href={'#' + item.target}>{t(item.title)}</a>)}
      <a href="#gallery-code">{t('Code examples')}</a>
    </nav>
    <ComponentExamples name={selected} select={select} openShell={() => previewPage(true)} />
    {!props.examplesOnly && <div className="flint-gallery">
      <section className="flint-panel flint-section" aria-labelledby="gallery-controls">
        <h2 id="gallery-controls">{t('Controls')}</h2>
        <p className="flint-field-hint">{t(canPersist ? 'Only the table layout can be saved.' : 'Changes to the examples stay on this page.')}</p>
        <div className="flint-gallery-buttons">
          <Button onClick={() => galleryNotification(t)}>{t('Show notification')}</Button>
          <Button variant="secondary" aria-haspopup="dialog" onClick={event => void reset(event.currentTarget)}>{t('Reset example')}</Button>
          <Button disabled>{t('Disabled')}</Button>
          <Checkbox checked={validate} onChange={event => setValidate(event.currentTarget.checked)}>{t('Show validation')}</Checkbox>
        </div>
        <div className="flint-gallery-fields">
          <div className="flint-field">
            <label htmlFor="gallery-product">{t('Product')}</label>
            <Input id="gallery-product" value={draft.title} onChange={event => setDraft({ ...draft, title: event.target.value })} />
          </div>
          <div className="flint-field">
            <label htmlFor="gallery-sku">SKU</label>
            <Input id="gallery-sku" required value={draft.sku} onChange={event => setDraft({ ...draft, sku: event.target.value })}
              aria-invalid={validate && !draft.sku.trim()} aria-describedby={validate && !draft.sku.trim() ? 'gallery-error' : undefined} />
            {validate && !draft.sku.trim() && <p className="flint-field-error" id="gallery-error">{t('This field is required.')}</p>}
          </div>
        </div>
        {sample && <>
          <p className="flint-field-hint">{`${t('Sample sources')} · Desk Lamp · 1248 · LMP-84`}</p>
          <EditorField prefix="gallery-" field={sample.field} value={slug} disabled={false}
            slug={gallerySlugControl(sample, slug, language)} onChange={value => setSlug(String(value ?? ''))}
            previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
        </>}
      </section>
      <section className="flint-gallery-table flint-list flint-panel flint-section" aria-labelledby="gallery-table">
        <h2 id="gallery-table">{t('Data table')}</h2>
        <div className="flint-gallery-buttons">
          <label htmlFor="gallery-display">{t('Table state')}</label>
          <select ref={displayControl} id="gallery-display" value={display} onChange={e => setDisplay(e.target.value)}>
            <option value="records">{t('Records')}</option>
            <option value="empty">{t('Empty table')}</option>
            <option value="loading">{t('Loading…')}</option>
            <option value="error">{t('Server error')}</option>
          </select>
          {canPersist && <Button variant="secondary" loading={saving} disabled={!table.dirty} onClick={saveLayout}>{t('Save table layout')}</Button>}
          <Button variant="secondary" disabled={display !== 'records'} aria-haspopup="dialog" onClick={() => setDrawer(true)}>{t('View details')}</Button>
        </div>
        <Drawer open={drawer} title={t('Product details')} onClose={() => setDrawer(false)}
          actions={<Button onClick={() => setDrawer(false)}>{t('Done')}</Button>}>
          <p>{`${t('Desk lamp')} · LT-002`}</p>
          <p>{`${t('In stock')} · ${quantity}`}</p>
        </Drawer>
        {display === 'loading' ? <div className="flint-gallery-loading" role="status" aria-busy="true">{t('Loading…')}</div> :
          display === 'error' ? <div className="flint-alert flint-actions" role="alert">
            {t('Could not load the sample table.')}
            <Button onClick={() => { setDisplay('records'); displayControl.current?.focus() }}>{t('Retry')}</Button>
          </div> :
          <DataGrid {...grid} rows={display === 'empty' ? [] : grid.rows} sort={sort} onSort={setSort} layout={table.layout} onLayoutChange={setLayout}
            narrowMode={table.narrowMode ?? 'table'} onNarrowModeChange={narrowMode => setCurrent({ ...table, narrowMode, dirty: true })}
          resizeLabel={column => t('Resize {name}', { name: column.label })} label={t('Data table')} emptyLabel={t('No records found.')} />}
      </section>
      {props.galleryCommand && <GalleryCommand key={generation} routes={props.galleryCommand} quantity={quantity} apply={setQuantity} />}
      <GallerySection key={'contact-' + generation} name="gallery-contact" label={t('Contact details')} initial={t('Reception')} />
      <GallerySection key={'delivery-' + generation} name="gallery-delivery" label={t('Delivery instructions')} initial={t('Main entrance')} />
      <section className="flint-panel flint-section" aria-labelledby="gallery-html-title">
        <h2 id="gallery-html-title">HTML</h2>
        <HtmlEditor id="gallery-html" label="HTML" value={draft.html} change={html => setDraft(current => ({ ...current, html }))} />
      </section>
      <section className="flint-panel flint-section" aria-labelledby="gallery-body-title">
        <h2 id="gallery-body-title">{t('Formatted text')}</h2>
        <label className="flint-sr-only" id="gallery-body-label" htmlFor="gallery-body">{t('Formatted text')}</label>
        <RichTextField id="gallery-body" value={draft.body} required={false} disabled={false}
          change={body => setDraft(current => ({ ...current, body }))} />
      </section>
      <Panel>
        <h2 id="gallery-tools">{t('Field options')}</h2>
        <div key={generation} className="flint-sample-fields">
          <div><label htmlFor="gallery-multi">{t('Search choices')}</label>
            <ChoicePicker id="gallery-multi" label={t('Search choices')} multiple choices={choices} value={chosen} onChange={setChosen} /></div>
          <div><label htmlFor="gallery-simple">{t('Simple list')}</label>
            <ChoicePicker id="gallery-simple" label={t('Simple list')} multiple listOnly choices={choices} value={chosen} onChange={setChosen} /></div>
          {props.gallerySearch && <div><label htmlFor="gallery-remote">{t('Server search by SKU')}</label>
            <ChoicePicker id="gallery-remote" label={t('Server search by SKU')} multiple source={props.gallerySearch}
              placeholder="LT-002" value={remote} onChange={setRemote} /></div>}
          <div>{t('Quality rating')}<Rating label={t('Quality rating')} value={rating} confirm onChange={setRating} /></div>
        </div>
        <EditorField key={generation + '-' + strict} prefix="gallery-" field={gallerySummary(t('Summary'), strict, counter)}
          value={summary} onChange={value => setSummary(String(value ?? ''))} disabled={false}
          previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
        <div className="flint-gallery-buttons">
          <Checkbox checked={strict} onChange={event => setStrict(event.currentTarget.checked)}>{t('Strict limit')}</Checkbox>
          <Checkbox checked={counter} onChange={event => setCounter(event.currentTarget.checked)}>{t('Show counter')}</Checkbox>
        </div>
        {(() => {
          const structured = galleryStructuredFields(t)
          return <>
            <div className="flint-sample-fields">
              <EditorField prefix="gallery-" field={structured.color} value={brandColor} onChange={value => setBrandColor(String(value ?? ''))}
                disabled={false} previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
              <EditorField prefix="gallery-" field={structured.meta} value={metaPairs}
                onChange={value => setMetaPairs(value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, string> : {})}
                disabled={false} previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
            </div>
            <div className="flint-gallery-buttons">
              <Checkbox checked={showLazyEditors} onChange={event => setShowLazyEditors(event.currentTarget.checked)}>
                {t('Show Markdown & Code editors')}
              </Checkbox>
            </div>
            {showLazyEditors && <div className="flint-sample-fields">
              <EditorField prefix="gallery-" field={structured.markdown} value={notes} onChange={value => setNotes(String(value ?? ''))}
                disabled={false} previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
              <EditorField prefix="gallery-" field={structured.code} value={snippet} onChange={value => setSnippet(String(value ?? ''))}
                disabled={false} previewAside={false} readOnlyFile={false} onFile={() => {}} onRetry={() => {}} onAdopt={() => {}} toggleRemoval={() => {}} />
            </div>}
          </>
        })()}
        <div className="flint-gallery-buttons">
          <Select aria-label={t('Status')} value={tone} onChange={event => setTone(event.currentTarget.value)}>
            {options.map(item => <option key={item.key} value={item.key}>{item.label}</option>)}
          </Select>
          <Tooltip text={t('Restore the initial status')}>{id =>
            <IconButton icon="refresh" label={t('Restore the initial status')} aria-describedby={id} onClick={() => setTone('info')} />
          }</Tooltip>
          <Checkbox checked={badge} onChange={event => setBadge(event.currentTarget.checked)}>{t('Show a badge')}</Checkbox>
        </div>
      </Panel>
      <Panel>
        <h2 id="gallery-feedback">{t('Status and feedback')}</h2>
        <Tabs items={options} activeKey={tone} onChange={setTone} label={t('Status and feedback')}>
          {item => <Alert tone={selectedTone.key} role="status">
            {badge && <Badge tone={selectedTone.key}>{item.label}</Badge>} {t('This is a sample notification.')}
          </Alert>}
        </Tabs>
      </Panel>
      <section className="flint-panel flint-section flint-example-code" aria-labelledby="gallery-code">
        <h2 id="gallery-code">{t('Code examples')}</h2>
        {examples.map(example => <details key={example.target}>
          <summary>{t(example.title)}</summary>
          {exampleLanguages.map(({ label, key }) => <div key={key}>
            <strong>{label}</strong><pre><code>{example[key]}</code></pre>
          </div>)}
        </details>)}
      </section>
    </div>}
  </Shell>
}
