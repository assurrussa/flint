// Read the mount chosen by the host from the server-rendered document.
export function panelBasePath(): string {
  if (typeof document === 'undefined') return '/admin'
  const base = document.querySelector<HTMLMetaElement>('meta[name="flint-base-path"]')?.content
  return base && (base === '/' || /^(\/[A-Za-z0-9_-]+)+$/.test(base)) ? base : '/admin'
}

export function panelURL(path = '/'): string {
  const base = panelBasePath()
  return path === '/' ? base : base.replace(/\/$/, '') + path
}
