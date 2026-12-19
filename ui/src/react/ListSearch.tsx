import { preventRepeatedEnter } from '../shared/navigation.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

interface Props {
  label: string
  value: string
  busy: boolean
  onSearch: (term: string) => void
}

export function ListSearch({ label, value, busy, onSearch }: Props) {
  const { t } = useLocale()
  return <form className="flint-list-search" role="search" onKeyDown={preventRepeatedEnter}
    onSubmit={event => {
      event.preventDefault()
      if (!busy) onSearch(String(new FormData(event.currentTarget).get('search') ?? ''))
    }}>
    <input autoComplete="off" type="search" name="search" defaultValue={value} aria-label={label} placeholder={label} />
    <Icon name="search" />
    <button className="flint-button flint-button-secondary" type="submit" disabled={busy}>{t('Search')}</button>
    <button className="flint-list-clear" type="button" disabled={busy} data-applied={!!value || undefined}
      aria-label={t('Clear search')} title={t('Clear search')} onClick={() => onSearch('')}><Icon name="close" /></button>
  </form>
}
