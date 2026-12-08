import { useEffect, useRef } from 'react'
import { mountGuestContent } from '../shared/guest.ts'

export function GuestPage() {
  const outlet = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (outlet.current) mountGuestContent(outlet.current)
  }, [])
  return <div className="flint-guest-outlet" ref={outlet} />
}
