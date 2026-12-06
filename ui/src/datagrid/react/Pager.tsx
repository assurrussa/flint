import { followGridLink, gridPageLinks, type GridPagerProps, type GridVisit } from '../contract.ts'

export function Pager(props: GridPagerProps) {
  const { page, options, navigation, busy, onVisit, href } = props
  const { previous, next, numbers } = gridPageLinks(page, options, navigation)
  const more = options?.style === 'load-more'
  function control(visit: GridVisit, label: string, current = false) {
    if (current) return <span aria-current="page">{label}</span>
    return href && !busy
      ? <a href={href(visit)} onClick={event => followGridLink(event.nativeEvent, visit, onVisit)}>{label}</a>
      : <button type="button" disabled={busy} onClick={() => onVisit(visit)}>{label}</button>
  }
  return <nav className="datagrid-pagination flint-pagination" aria-label={props.label ?? 'Pagination'}>
    {!!options?.sizes?.length && <label>{props.sizeLabel ?? 'Rows per page'}
      <select value={page.pageSize} disabled={busy} onChange={event => onVisit({ size: Number(event.target.value) })}>
        {options.sizes.map(size => <option key={size} value={size}>{size}</option>)}
      </select>
    </label>}
    {navigation?.restart && control({}, props.restartLabel ?? 'First page')}
    {!more && (previous ? control(previous, props.previousLabel ?? 'Previous') :
      !href && <button type="button" disabled>{props.previousLabel ?? 'Previous'}</button>)}
    {numbers.map((number, index) => <span key={number ?? 'gap-' + index}>
      {number === null ? <span aria-hidden="true">…</span> : control({ page: number }, String(number), number === page.page)}
    </span>)}
    {next && control(more ? { ...next, append: true } : next, more ? (props.moreLabel ?? 'Load more') : (props.nextLabel ?? 'Next'))}
    {!next && !more && !href && <button type="button" disabled>{props.nextLabel ?? 'Next'}</button>}
  </nav>
}
