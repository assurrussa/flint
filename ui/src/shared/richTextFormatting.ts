import { Mark, Node } from '@tiptap/core'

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

export const LinkMark = Mark.create({
  name: 'link',
  inclusive: false,
  addAttributes: () => ({
    href: {
      default: null,
      parseHTML: element => {
        const href = element.getAttribute('href') ?? ''
        return validateRichTextLinkHref(href) || null
      },
      renderHTML: attributes => {
        const href = validateRichTextLinkHref(String(attributes.href ?? ''))
        if (!href) return {}
        const external = href.toLowerCase().startsWith('https://')
        return {
          href,
          rel: 'noopener noreferrer',
          ...(external ? { target: '_blank' } : {}),
        }
      },
    },
  }),
  parseHTML: () => [{ tag: 'a[href]' }],
  renderHTML: ({ HTMLAttributes }) => {
    if (!HTMLAttributes.href) return ['span', 0]
    return ['a', HTMLAttributes, 0]
  },
})

export interface RichTextInlineRun {
  text: string
  href?: string
  bold?: boolean
  italic?: boolean
  hardBreak?: boolean
}

export interface RichTextDisplayBlock {
  type: 'paragraph' | 'heading' | 'blockquote' | 'codeBlock' | 'listItem'
  level?: number
  ordered?: boolean
  runs: RichTextInlineRun[]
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
            if (child.type === 'paragraph') runs.push(...collectInlineRuns(child.content, true))
          }
          out.push({ type: 'listItem', ordered: node.type === 'orderedList', runs })
        }
      }
      break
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

export const Heading = Node.create({
  name: 'heading',
  group: 'block',
  content: 'inline*',
  defining: true,
  addAttributes: () => ({ level: { default: 2, rendered: false } }),
  parseHTML: () => headingLevels.map(level => ({ tag: `h${level}`, attrs: { level } })),
  renderHTML: ({ node }) => {
    const level = headingLevels.find(item => item === node.attrs.level) ?? 2
    return [`h${level}`, 0]
  },
})

export const Blockquote = Node.create({
  name: 'blockquote',
  group: 'block',
  content: 'paragraph+',
  defining: true,
  parseHTML: () => [{ tag: 'blockquote' }],
  renderHTML: () => ['blockquote', 0],
})

export const ListItem = Node.create({
  name: 'listItem',
  content: 'paragraph+',
  defining: true,
  parseHTML: () => [{ tag: 'li' }],
  renderHTML: () => ['li', 0],
  addKeyboardShortcuts() {
    return {
      Enter: () => this.editor.commands.splitListItem(this.name),
    }
  },
})

function list(name: string, tag: string) {
  return Node.create({
    name,
    group: 'block list',
    content: 'listItem+',
    parseHTML: () => [{ tag }],
    renderHTML: () => [tag, 0],
  })
}

export const BulletList = list('bulletList', 'ul')
export const OrderedList = list('orderedList', 'ol')

export const CodeBlock = Node.create({
  name: 'codeBlock',
  group: 'block',
  content: 'text*',
  marks: '',
  code: true,
  defining: true,
  isolating: true,
  parseHTML: () => [{ tag: 'pre', preserveWhitespace: 'full' }],
  renderHTML: () => ['pre', ['code', 0]],
  addKeyboardShortcuts() {
    return { 'Mod-Enter': () => this.editor.commands.exitCode() }
  },
})
