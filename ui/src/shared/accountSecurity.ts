export interface AccountSecurityView {
  action: string
  message?: string
  lockedMessage?: string
  loginUrl?: string
  loginLabel?: string
  sections: Array<{
    id: string
    title: string
    text?: string[]
    inputs?: Array<{
      name: string
      label: string
      hint?: string
      type?: string
      autocomplete?: string
      inputMode?: 'numeric'
      min?: number
      max?: number
    }>
    buttons?: Array<{ action: string; label: string; secondary?: boolean }>
  }>
}
