import { Link, router } from '@inertiajs/react'
import type { FormEvent } from 'react'

import type { ListProps } from '../shared/contracts.ts'
import { display, filterValues, pageURL } from '../shared/list.ts'
import { Shell } from './Shell.tsx'

export function IndexPage(props: ListProps) {
  const { resource, rows = [], filters = {}, page, pageSize, total } = props
  const columns = resource.fields.filter(field => field.read)
  const filterFields = resource.fields.filter(field => field.filter)

  function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    router.get(resource.url, filterValues(event.currentTarget))
  }

  return (
    <Shell {...props} title={resource.title} active={resource.url}>
      <header className="flint-heading">
        <h1>{resource.title}</h1>
        {resource.canCreate && <Link className="flint-button" href={resource.url + '/create'}>New record</Link>}
      </header>
      <section className="flint-panel" aria-label={resource.title}>
        {filterFields.length > 0 && (
          <form className="flint-filters" onSubmit={filter} key={JSON.stringify(filters)}>
            {filterFields.map(field => (
              <div key={field.key} className="flint-field">
                <label htmlFor={`filter-${field.key}`}>{field.label}</label>
                <input id={`filter-${field.key}`} name={`filter.${field.key}`} defaultValue={filters[field.key] ?? ''} />
              </div>
            ))}
            <button className="flint-button flint-button-secondary" type="submit">Filter</button>
            {Object.keys(filters).length > 0 && <Link href={resource.url}>Clear filters</Link>}
          </form>
        )}
        <div className="flint-table-wrap">
          {rows.length > 0 ? (
            <table className="flint-table">
              <thead>
                <tr>
                  {columns.map(field => <th scope="col" key={field.key}>{field.label}</th>)}
                  <th scope="col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {rows.map(row => (
                  <tr key={row.id}>
                    {columns.map(field => <td key={field.key}>{display(row.values[field.key])}</td>)}
                    <td>{row.editUrl && <Link href={row.editUrl}>Edit</Link>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : <p className="flint-empty">No records found.</p>}
        </div>
        <div className="flint-pagination" aria-label="Pagination">
          <span className="flint-count">{total} {total === 1 ? 'record' : 'records'}</span>
          {page > 1 && <Link href={pageURL(props, page - 1)}>Previous</Link>}
          {page * pageSize < total && <Link href={pageURL(props, page + 1)}>Next</Link>}
        </div>
      </section>
    </Shell>
  )
}
