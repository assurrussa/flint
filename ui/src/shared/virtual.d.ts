declare module 'virtual:flint-fields' {
  const fields: Record<string, unknown>
  export default fields
}

declare module 'virtual:flint-pages' {
  const pages: Record<string, () => Promise<unknown>>
  export const extensionMessages: Record<string, Record<string, string>>
  export const automaticPages: readonly string[]
  export default pages
}

declare module 'virtual:flint-slots' {
  const slots: Record<string, unknown>
  export default slots
}

declare module 'virtual:flint-guest-slots' {
  const slots: Record<string, unknown>
  export default slots
}
