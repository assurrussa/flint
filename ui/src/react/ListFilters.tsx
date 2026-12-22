import { useState, type FormEvent, type ReactNode } from 'react'

import { parseMultiFilter, toggleChecked, type ListFilter } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { preventRepeatedEnter } from '../shared/navigation.ts'
import { isRangeFilterKind, parseRange } from '../shared/temporal.ts'
import { ChoicePicker } from './ChoicePicker.tsx'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

function MultiFilterControl({ id, name, label, tip, choices, initial }: {
  id: string; name: string; label: string; tip?: string
  choices: NonNullable<ListFilter['choices']>; initial: string
}) {
  const [selected, setSelected] = useState<string[]>(() => parseMultiFilter(initial))
  return (
    <div className="flint-field" data-flint-tooltip={tip}>
      <label htmlFor={id}>{label}</label>
      <ChoicePicker id={id} label={label} multiple listOnly choices={choices} value={selected}
        onChange={next => setSelected(Array.isArray(next) ? next : [])} />
      <input type="hidden" name={name} value={selected.join(',')} />
    </div>
  )
}

function FilterControl({ filter, value }: { filter: ListFilter, value: string }) {
  const { language, t } = useLocale()
  const id = 'filter-' + filter.key
  const name = 'filter.' + filter.key
  const label = localized(language, filter.label, filter.labels)
  const tip = filter.tooltip && t(filter.tooltip)
  if (filter.kind === 'toggle') {
    return <label className="flint-filter-toggle" data-flint-tooltip={tip}>
      <input id={id} name={name} type="checkbox" value="true" defaultChecked={toggleChecked(value, filter.defaultChecked)} />
      {label}
    </label>
  }
  if (isRangeFilterKind(filter.kind)) {
    const { from, to } = parseRange(value)
    const inputType = filter.kind === 'date_range' ? 'date' : 'text'
    const inputMode = filter.kind === 'int_range' ? 'numeric'
      : filter.kind === 'decimal_range' || filter.kind === 'number_range' ? 'decimal' : undefined
    if (filter.kind === 'multiselect' && filter.choices) {
    return <MultiFilterControl id={id} name={name} label={label} tip={tip} choices={filter.choices} initial={value} />
  }
  return (
      <div className="flint-field" data-flint-tooltip={tip}>
        <label htmlFor={id + '-from'}>{label}</label>
        <div className="flint-range-filter">
          <input id={id + '-from'} name={name + '.from'} type={inputType} inputMode={inputMode}
            placeholder={t('From')} aria-label={`${label} — ${t('From')}`} defaultValue={from} />
          <span aria-hidden="true">–</span>
          <input id={id + '-to'} name={name + '.to'} type={inputType} inputMode={inputMode}
            placeholder={t('To')} aria-label={`${label} — ${t('To')}`} defaultValue={to} />
        </div>
      </div>
    )
  }
  if (filter.kind === 'multiselect' && filter.choices) {
    return <MultiFilterControl id={id} name={name} label={label} tip={tip} choices={filter.choices} initial={value} />
  }
  return (
    <div className="flint-field" data-flint-tooltip={tip}>
      <label htmlFor={id}>{label}</label>
      {filter.choices ? (
          <select id={id} name={name} defaultValue={value}>
            <option value="">{t('Any')}</option>
            {filter.choices.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
          </select>
        ) : <input id={id} name={name} type={filter.kind === 'date' ? 'date' : 'text'} defaultValue={value}
          inputMode={filter.kind === 'integer' ? 'numeric' : filter.kind === 'decimal' || filter.kind === 'float' ? 'decimal' : undefined} />}
    </div>
  )
}

interface Visibility {
  open: boolean
  count: number
}

export function ListFiltersButton({ open, count, onToggle }: Visibility & { onToggle: () => void }) {
  const { t } = useLocale()
  return <button className="flint-button flint-button-secondary" type="button" aria-expanded={open}
          aria-label={count ? t('Filters') + ' ' + count : t('Filters')} title={t('Filters')}
          aria-controls="flint-list-filters" onKeyDown={preventRepeatedEnter}
          onClick={onToggle}>
    <Icon name="filters" /><span className="flint-tool-text">{t('Filters')} </span>
    {count > 0 && <span className="flint-filter-count" aria-hidden="true">{count}</span>}
  </button>
}

interface Props extends Visibility {
  fields: ListFilter[]
  values: Record<string, string>
  busy: boolean
  children?: ReactNode
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
  onReset: () => void
}

export function ListFilters({ fields, values, count, open, busy, children, onSubmit, onReset }: Props) {
  const { t } = useLocale()
  return <form id="flint-list-filters" onKeyDown={preventRepeatedEnter} className="flint-filters" onSubmit={onSubmit} hidden={!open} key={JSON.stringify(values)}>
    {children}
    <div className="flint-filter-fields">
      {fields.map(field => <FilterControl key={field.key} filter={field} value={values[field.key] ?? ''} />)}
    </div>
    <div className="flint-filter-actions">
      <button className="flint-button flint-button-secondary" type="submit" disabled={busy}>{t('Apply filters')}</button>
      {count > 0 && <button className="flint-button flint-button-secondary" type="button" disabled={busy}
        onClick={onReset}>{t('Reset filters')}</button>}
    </div>
  </form>
}
