import { Link, router } from '@inertiajs/react'
import type { FormEvent } from 'react'

import type { Filter, ListProps } from '../shared/contracts.ts'
import { display, filterValues, pageURL, resourceFilters } from '../shared/list.ts'
import { localized, recordCount } from '../shared/locale.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

function FilterControl({ filter, value }: { filter: Filter, value: string }) {
  const { language, t } = useLocale()
  const id = 'filter-' + filter.key
  const name = 'filter.' + filter.key
  return (
    <div className="flint-field">
      <label htmlFor={id}>{localized(language, filter.label, filter.labels)}</label>
      {filter.kind === 'toggle' ? <input id={id} name={name} type="checkbox" value="true" defaultChecked={value === 'true'} />
        : filter.kind === 'boolean' ? (
          <select id={id} name={name} defaultValue={value}>
            <option value="">{t('Any')}</option><option value="true">{t('Yes')}</option><option value="false">{t('No')}</option>
          </select>
        ) : <input id={id} name={name} defaultValue={value} inputMode={filter.kind === 'integer' ? 'numeric' : undefined} />}
    </div>
  )
}

export function IndexPage(props: ListProps) {
  const { resource, rows = [], filters = {}, page, pageSize, total } = props
  const columns = resource.fields.filter(field => field.read)
  const filterFields = resourceFilters(resource)
  const { language, t } = useLocale()
  const title = localized(language, resource.title, resource.titles)

  function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    router.get(resource.url, filterValues(event.currentTarget))
  }

  return (
    <Shell {...props} title={title} active={resource.url}>
      <header className="flint-heading">
        <h1>{title}</h1>
        {resource.canCreate && (
          <Link className="flint-button" href={resource.url + '/create'}><Icon name="plus" />{t('New record')}</Link>
        )}
      </header>
      <section className="flint-panel" aria-label={title}>
        {filterFields.length > 0 && (
          <form className="flint-filters" onSubmit={filter} key={JSON.stringify(filters)}>
            {filterFields.map(field => <FilterControl key={field.key} filter={field} value={filters[field.key] ?? ''} />)}
            <button className="flint-button flint-button-secondary" type="submit">{t('Filter')}</button>
            {Object.keys(filters).length > 0 && <Link href={resource.url}>{t('Clear filters')}</Link>}
          </form>
        )}
        <div className="flint-table-wrap">
          {rows.length > 0 ? (
            <table className="flint-table">
              <thead>
                <tr>
                  {columns.map(field => <th scope="col" key={field.key}>{localized(language, field.label, field.labels)}</th>)}
                  <th scope="col">{t('Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map(row => (
                  <tr key={row.id}>
                    {columns.map(field => <td key={field.key}>{display(row.values[field.key], language)}</td>)}
                    <td>{row.editUrl && <Link href={row.editUrl}>{t('Edit')}</Link>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : <p className="flint-empty">{t('No records found.')}</p>}
        </div>
        <div className="flint-pagination" aria-label={t('Pagination')}>
          <span className="flint-count">{recordCount(language, total)}</span>
          {page > 1 && <Link href={pageURL(props, page - 1)}>{t('Previous')}</Link>}
          {page * pageSize < total && <Link href={pageURL(props, page + 1)}>{t('Next')}</Link>}
        </div>
      </section>
    </Shell>
  )
}
