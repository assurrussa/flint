import { useRef } from 'react'
import type { GridDensity, GridPin } from '../contract.ts'
import { densityOptions, layoutEditor, maxWidth, minWidth, pinOptions, type GridLayoutEditorProps } from '../layout.ts'
import '../grid.css'

export function GridLayoutEditor(props: GridLayoutEditorProps) {
  const { rows, update, column, resize, move, t } = layoutEditor(props)
  const source = useRef<string>('')
  return <div className="datagrid-settings">
    <div className="datagrid-setting">
      <label>{t('Density')}
        <select value={props.layout.density ?? ''} onChange={event => update({ density: event.target.value as GridDensity || undefined })}>
          {densityOptions.map(([value, label]) => <option key={value} value={value}>{t(label)}</option>)}
        </select>
      </label>
      <label><input type="checkbox" checked={!!props.layout.stickyHeader}
        onChange={event => update({ stickyHeader: event.target.checked })} />{t('Sticky header')}</label>
    </div>
    <h3>{t('Columns')}</h3>
    <ol className="datagrid-column-list">
      {rows.map(({ key, label, hidden, lastVisible, pin, width, index }) => <li key={key}
        onDragOver={event => { if (source.current) event.preventDefault() }}
        onDrop={event => { event.preventDefault(); move(source.current, index); source.current = '' }}>
        <span className="datagrid-grip" aria-hidden="true" draggable onDragEnd={() => { source.current = '' }}
          onDragStart={event => { source.current = key; event.dataTransfer.setData('text/plain', label) }}>⠿</span>
        <label><input type="checkbox" disabled={lastVisible} checked={!hidden}
          onChange={event => column(key, { hidden: !event.target.checked })} />{label}</label>
        <div className="datagrid-position">
          <button type="button" disabled={!index} aria-label={t('Move up') + ' · ' + label}
            onClick={() => move(key, index - 1)}>↑</button>
          <button type="button" disabled={index === rows.length - 1} aria-label={t('Move down') + ' · ' + label}
            onClick={() => move(key, index + 1)}>↓</button>
        </div>
        <div className="datagrid-measure">
          <span aria-hidden="true">{t('Width, px')}</span>
          <span aria-hidden="true">{t('Pinning')}</span>
          <input type="number" key={width ?? 'auto'} aria-label={t('Width in pixels') + ' · ' + label}
            placeholder={t('Auto')} min={minWidth} max={maxWidth} defaultValue={width}
            onKeyDown={event => { if (event.key === 'Enter') event.currentTarget.blur() }}
            onBlur={event => resize(key, event.target)} />
          <select aria-label={t('Pin column') + ' · ' + label} value={pin ?? ''}
            onChange={event => column(key, { pin: event.target.value as GridPin || undefined })}>
            {pinOptions.map(([value, title]) => <option key={value} value={value}>{t(title)}</option>)}
          </select>
        </div>
      </li>)}
    </ol>
  </div>
}
