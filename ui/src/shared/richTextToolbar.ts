const paths = {
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  bold: 'M6 4h8a4 4 0 0 1 0 8H6m8 0a4 4 0 0 1 0 8H6V4',
  underline: 'M6 4v7a6 6 0 0 0 12 0V4M4 21h16',
  clear: 'M4 6h14M11 6 7 19m7-6 7 7m0-7-7 7',
  italic: 'M19 4h-9m4 0-4 16m4 0H5',
  heading: 'M6 5v14m12-14v14M6 12h12',
  close: 'm6 6 12 12M18 6 6 18',
  bullets: 'M4 6h.01M4 12h.01M4 18h.01M9 6h11M9 12h11M9 18h11',
  numbered: 'M4 7V4m0 0L3 5m0 5a1 1 0 1 1 2 0c0 1-2 2-2 3h2m-2 3h2l-1 2a1 1 0 1 1-1 2m6-14h11M9 12h11M9 18h11',
  quote: 'M4 8h6v5c0 3-2 4-4 4m-2-9v5h6m4-5h6v5c0 3-2 4-4 4m-2-9v5h6',
  undo: 'm8 5-5 5 5 5m-5-5h11a5 5 0 0 1 0 10',
  redo: 'm16 5 5 5-5 5m5-5H10a5 5 0 0 0 0 10',
  table: 'M3 4h18v16H3zM3 10h18M3 15h18M9 10v10m6-10v10',
  code: 'm8 6-6 6 6 6m8-12 6 6-6 6m-2-14-4 16',
  image: 'M3 4h18v16H3zM3 17l5-5 4 4 4-5 5 6M15 8h.01',
  video: 'M3 5h18v14H3zM10 9l5 3-5 3z',
  link: 'M10 13a5 5 0 0 0 7.07 0l2.83-2.83a5 5 0 0 0-7.07-7.07L11 4.93M14 11a5 5 0 0 0-7.07 0L4.1 13.83a5 5 0 0 0 7.07 7.07L13 19.07',
} as const

export function richTextIcon(button: HTMLButtonElement, key: keyof typeof paths) {
  const ns = 'http://www.w3.org/2000/svg'
  const icon = document.createElementNS(ns, 'svg')
  const path = document.createElementNS(ns, 'path')
  icon.setAttribute('viewBox', '0 0 24 24')
  icon.setAttribute('aria-hidden', 'true')
  icon.setAttribute('focusable', 'false')
  path.setAttribute('d', paths[key])
  icon.append(path)
  button.className = 'flint-richtext-tool'
  button.replaceChildren(icon)
}

export function richTextLabel(button: HTMLButtonElement, label: string) {
  button.setAttribute('aria-label', label)
  button.title = label
}

export function richTextGroup(...buttons: HTMLElement[]) {
  const group = document.createElement('div')
  group.className = 'flint-richtext-toolgroup'
  group.append(...buttons)
  return group
}

// Keep one set of buttons. A container query exposes them inline in a wide
// editor or behind a disclosure in a narrow drawer, without remounting it.
export function richTextOverflow(toolbar: HTMLElement, ...buttons: HTMLButtonElement[]) {
  const more = document.createElement('button')
  more.type = 'button'
  richTextIcon(more, 'more')
  more.classList.add('flint-richtext-more')
  more.setAttribute('aria-expanded', 'false')
  const extra = richTextGroup(...buttons)
  extra.classList.add('flint-richtext-extra')
  toolbar.append(more, extra)
  // Pointer actions keep the selection and virtual keyboard in the editor.
  more.addEventListener('pointerdown', event => event.preventDefault())
  more.addEventListener('click', () => {
    more.setAttribute('aria-expanded', String(more.getAttribute('aria-expanded') !== 'true'))
  })
  toolbar.addEventListener('keydown', event => {
    if (event.key !== 'Escape' || more.getAttribute('aria-expanded') !== 'true' || !more.getClientRects().length) return
    event.preventDefault()
    event.stopPropagation()
    more.setAttribute('aria-expanded', 'false')
    more.focus()
  })
  return (id: string, label: string, visible = true) => {
    richTextLabel(more, label)
    extra.id = id + '-more-tools'
    more.setAttribute('aria-controls', extra.id)
    more.hidden = extra.hidden = !visible
    if (!visible) more.setAttribute('aria-expanded', 'false')
  }
}
