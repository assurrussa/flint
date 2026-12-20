// Use the same files as the live previews. Source is displayed only as text.
export const sources = import.meta.glob<string>(['./examples/*.{tsx,vue}', '!./examples/Button.*'], {
  eager: true, query: '?raw', import: 'default',
})
