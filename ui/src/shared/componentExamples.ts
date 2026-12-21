// Vite can list the keys without importing the other demos or their source.
export const examples = Object.keys(import.meta.glob('./examples/*.tsx')).map(path => path.slice('./examples/'.length, -4)).sort()
const button = import.meta.glob<string>('./examples/Button.{tsx,vue}', { eager: true, query: '?raw', import: 'default' })
export const clients = [{ key: 'React', label: 'React' }, { key: 'Vue', label: 'Vue' }]

export function hasStandalonePackage(name: string) {
  return name === 'Form' || name === 'Wizard' || name === 'DataGrid'
}

export function sourceFor(name: string, client: string, standalone: boolean, sources?: Record<string, string>) {
  const path = './examples/' + name + (client === 'React' ? '.tsx' : '.vue')
  const source = button[path] ?? sources?.[path] ?? ''
  if (!standalone || !hasStandalonePackage(name)) return source
  const pkg = '@assurrussa/flint-' + client.toLowerCase()
  return source.replaceAll(pkg + '/', pkg + '-components/')
}

// Keep the first paint free, then start one import for the remaining examples.
// Selecting a component can start the same import sooner.
export function loadExamples(selected: string, load: () => void) {
  if (selected !== 'Button') return load()
  let idle: number | undefined
  let timer: number | undefined
  const id = requestAnimationFrame(() => {
    if (typeof requestIdleCallback === 'function') idle = requestIdleCallback(load, { timeout: 1500 })
    else timer = window.setTimeout(load, 0)
  })
  return () => {
    cancelAnimationFrame(id)
    if (idle !== undefined) cancelIdleCallback(idle)
    clearTimeout(timer)
  }
}

export async function copyExample(code: HTMLElement) {
  const text = code.textContent
  try {
    await navigator.clipboard.writeText(text)
    return 'Code copied'
  } catch {
    // Non-secure intranet origins and restricted iframes can still select text.
    if (!code.isConnected || code.textContent !== text) return ''
    code.focus()
    const range = document.createRange()
    range.selectNodeContents(code)
    const selection = window.getSelection()
    selection?.removeAllRanges()
    selection?.addRange(range)
    return 'Code selected. Copy it from the page.'
  }
}
