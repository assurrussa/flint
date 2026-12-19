// Read exactly the files compiled for the live preview. Code is displayed
// as text. A visitor can never run edited text or choose an import path.
const react = import.meta.glob<string>('./examples/*.tsx', { eager: true, query: '?raw', import: 'default' })
const vue = import.meta.glob<string>('./examples/*.vue', { eager: true, query: '?raw', import: 'default' })

export const examples = Object.keys(react).map(path => path.slice('./examples/'.length, -4)).sort()
export const clients = [{ key: 'React', label: 'React' }, { key: 'Vue', label: 'Vue' }]

export function sourceFor(name: string, client: string) {
  return client === 'React' ? react['./examples/' + name + '.tsx'] : vue['./examples/' + name + '.vue']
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
