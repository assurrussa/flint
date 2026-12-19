import { preventRepeatedEnter } from '../shared/navigation.ts'
import '../shared/activeFilters.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

interface Props {
  activeFilters: { key: string, label: string, value: string }[]
  filtersOpen: boolean
  busy: boolean
  onReset: () => void
  onRemove: (key: string, index: number) => void
}

export function ActiveFilters({ activeFilters, filtersOpen, busy, onReset, onRemove }: Props) {
  const { t } = useLocale()
  return <div className="flint-filter-strip">
    <div className="flint-active-filters" role="group" aria-label={t('Active filters')}>
      {activeFilters.map((filter, index) => (
        <button key={filter.key} type="button" aria-label={t('Remove filter {name}', { name: filter.label })}
          aria-description={filter.value || undefined} aria-disabled={busy}
          onKeyDown={preventRepeatedEnter} onClick={() => onRemove(filter.key, index)}>
          <span>{filter.label}{filter.value && <> · <strong>{filter.value}</strong></>}</span>
          <Icon name="close" />
        </button>
      ))}
    </div>
    {!filtersOpen && <button className="flint-filter-reset" type="button"
      onKeyDown={preventRepeatedEnter} aria-disabled={busy}
      onClick={onReset}>{t('Reset filters')}</button>}
  </div>
}
