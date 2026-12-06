import { changeGridSize, followGridLink, type GridPagerProps } from '../contract.ts'

export function Pager(props: GridPagerProps) {
  const { pager, pageSize, busy, onNavigate } = props
  function link(url: string, label: string) {
    return busy ? <span aria-disabled="true">{label}</span> :
      <a href={url} onClick={event => followGridLink(event.nativeEvent, url, onNavigate)}>{label}</a>
  }
  return <nav className="datagrid-pagination flint-pagination" aria-label={props.label ?? 'Pagination'}>
    {!!pager.sizes?.length && <label>{props.sizeLabel ?? 'Rows per page'}
      <select value={pageSize} disabled={busy}
        onChange={event => changeGridSize(event.target.selectedOptions[0]?.dataset.url ?? '', onNavigate)}>
        {pager.sizes.map(choice => <option key={choice.size} value={choice.size} data-url={choice.url}>{choice.size}</option>)}
      </select>
    </label>}
    {pager.first && link(pager.first, props.restartLabel ?? 'First page')}
    {pager.previous && link(pager.previous, props.previousLabel ?? 'Previous')}
    {pager.links?.map((item, index) => <span key={item.label ?? 'gap-' + index}>
      {item.active ? <span aria-current="page">{item.label}</span> : item.url
        ? link(item.url, item.label ?? '') : <span aria-hidden="true">…</span>}
    </span>)}
    {pager.next && link(pager.next, props.nextLabel ?? 'Next')}
  </nav>
}
