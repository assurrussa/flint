import type { ReactNode } from 'react'

export default function GuestLayout({ children }: { children: ReactNode }) {
  return <div className="auth-page" data-testid="custom-guest-layout">{children}</div>
}
