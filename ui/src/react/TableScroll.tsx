import { type ReactNode, useLayoutEffect, useRef } from 'react'
import { observeTableScroll } from '../shared/tableScroll.ts'

export function TableScroll({ children }: { children: ReactNode }) {
  const area = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (area.current) return observeTableScroll(area.current)
  }, [])
  return <div ref={area} className="flint-table-wrap">{children}</div>
}
