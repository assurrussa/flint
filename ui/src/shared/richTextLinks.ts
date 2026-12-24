export const headingLevels = [2, 3, 4, 5, 6] as const

export function validateRichTextLinkHref(raw: string): string {
  if (typeof raw !== 'string') return ''
  if (!raw || raw.length > 2048 || raw.trim() !== raw || /[\x00-\x1f\x7f]/.test(raw)) return ''
  if (raw.startsWith('/')) {
    return !raw.startsWith('//') && !raw.includes('\\') ? raw : ''
  }
  const lower = raw.toLowerCase()
  if (lower.startsWith('mailto:')) {
    const addr = raw.slice('mailto:'.length)
    if (!addr || /[?#\s]/.test(addr)) return ''
    return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(addr) ? raw : ''
  }
  if (lower.startsWith('https://')) {
    if (/[\\\s]/.test(raw)) return ''
    const authority = /^https:\/\/([^/?#]+)/i.exec(raw)?.[1]
    if (!authority || authority.includes('@') || authority.endsWith(':')) return ''
    try {
      const url = new URL(raw)
      if (url.protocol === 'https:' && url.hostname && !url.username && !url.password) return raw
    } catch {
      return ''
    }
  }
  return ''
}

export interface RichTextInlineRun {
  text: string
  href?: string
  bold?: boolean
  italic?: boolean
  hardBreak?: boolean
}

export interface RichTextTableCell {
  header: boolean
  runs: RichTextInlineRun[]
}

export interface RichTextDisplayBlock {
  type: 'paragraph' | 'heading' | 'blockquote' | 'codeBlock' | 'listItem' | 'table'
  level?: number
  ordered?: boolean
  runs: RichTextInlineRun[]
  rows?: RichTextTableCell[][]
}

interface RawRichTextNode {
  type?: string
  text?: string
  attrs?: { level?: number; href?: string }
  content?: RawRichTextNode[]
  marks?: { type?: string; attrs?: { href?: string } }[]
}

function collectInlineRuns(nodes: RawRichTextNode[] | undefined, allowLinks: boolean): RichTextInlineRun[] {
  if (!Array.isArray(nodes)) return []
  const runs: RichTextInlineRun[] = []
  for (const node of nodes) {
    if (node.type === 'hardBreak') {
      runs.push({ text: '', hardBreak: true })
      continue
    }
    if (node.type !== 'text' || typeof node.text !== 'string' || !node.text) continue
    let bold = false
    let italic = false
    let href: string | undefined
    if (Array.isArray(node.marks)) {
      for (const mark of node.marks) {
        if (mark.type === 'bold') bold = true
        else if (mark.type === 'italic') italic = true
        else if (allowLinks && mark.type === 'link') {
          const valid = validateRichTextLinkHref(String(mark.attrs?.href ?? ''))
          if (valid) href = valid
        }
      }
    }
    runs.push({ text: node.text, ...(href && { href }), ...(bold && { bold }), ...(italic && { italic }) })
  }
  return runs
}

function pushDisplayBlocks(node: RawRichTextNode, out: RichTextDisplayBlock[], ordered = false) {
  switch (node.type) {
    case 'paragraph':
      out.push({ type: 'paragraph', runs: collectInlineRuns(node.content, true) })
      break
    case 'heading': {
      const level = headingLevels.find(item => item === node.attrs?.level) ?? 2
      out.push({ type: 'heading', level, runs: collectInlineRuns(node.content, true) })
      break
    }
    case 'blockquote':
      for (const child of node.content ?? []) {
        if (child.type === 'paragraph') out.push({ type: 'blockquote', runs: collectInlineRuns(child.content, true) })
      }
      break
    case 'codeBlock':
      out.push({ type: 'codeBlock', runs: collectInlineRuns(node.content, false) })
      break
    case 'bulletList':
    case 'orderedList':
      for (const item of node.content ?? []) {
        if (item.type === 'listItem') {
          const runs: RichTextInlineRun[] = []
          for (const child of item.content ?? []) {
            if (child.type === 'paragraph') {
              if (runs.length) runs.push({ text: '', hardBreak: true })
              runs.push(...collectInlineRuns(child.content, true))
            }
          }
          out.push({ type: 'listItem', ordered: node.type === 'orderedList', runs })
        }
      }
      break
    case 'table': {
      const rows: RichTextTableCell[][] = []
      for (const row of node.content ?? []) {
        if (row.type !== 'tableRow') continue
        const cells: RichTextTableCell[] = []
        for (const cell of row.content ?? []) {
          if (cell.type !== 'tableHeader' && cell.type !== 'tableCell') continue
          const runs: RichTextInlineRun[] = []
          for (const child of cell.content ?? []) {
            if (child.type === 'paragraph') {
              if (runs.length) runs.push({ text: '', hardBreak: true })
              runs.push(...collectInlineRuns(child.content, true))
            }
          }
          cells.push({ header: cell.type === 'tableHeader', runs })
        }
        if (cells.length) rows.push(cells)
      }
      if (rows.length) out.push({ type: 'table', runs: [], rows })
      break
    }
    default:
      if (ordered) return
  }
}

export function parseRichTextBlocks(raw?: string): RichTextDisplayBlock[] | null {
  if (!raw) return null
  try {
    const doc = JSON.parse(raw) as RawRichTextNode
    if (doc?.type !== 'doc' || !Array.isArray(doc.content)) return null
    const blocks: RichTextDisplayBlock[] = []
    for (const child of doc.content) pushDisplayBlocks(child, blocks)
    return blocks
  } catch {
    return null
  }
}
