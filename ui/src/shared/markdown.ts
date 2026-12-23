// Safe AST parser for Markdown previews. Never evaluates or emits raw HTML.
// All links are filtered to http(s)://, mailto:, or safe relative paths.

export type MarkdownInline =
  | { type: 'text'; text: string }
  | { type: 'strong'; children: MarkdownInline[] }
  | { type: 'em'; children: MarkdownInline[] }
  | { type: 'code'; text: string }
  | { type: 'link'; text: string; href: string }

export type MarkdownBlock =
  | { type: 'heading'; level: 1 | 2 | 3 | 4; children: MarkdownInline[] }
  | { type: 'paragraph'; children: MarkdownInline[] }
  | { type: 'code'; language: string; code: string }
  | { type: 'blockquote'; children: MarkdownInline[] }
  | { type: 'list'; ordered: boolean; items: MarkdownInline[][] }
  | { type: 'hr' }

export function safeMarkdownHref(raw: string): string | undefined {
  const trimmed = raw.trim()
  if (!trimmed) return undefined
  if (/^\/(?![/\\])/.test(trimmed) && !trimmed.includes('\\')) return trimmed
  if (trimmed.startsWith('#')) return trimmed
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:' || parsed.protocol === 'mailto:') {
      return parsed.href
    }
  } catch {
    return undefined
  }
  return undefined
}

export function parseMarkdownInlines(input: string): MarkdownInline[] {
  const out: MarkdownInline[] = []
  let i = 0
  let buf = ''
  const flush = () => {
    if (buf) {
      out.push({ type: 'text', text: buf })
      buf = ''
    }
  }

  while (i < input.length) {
    // Inline code `...`
    if (input[i] === '`') {
      const end = input.indexOf('`', i + 1)
      if (end > i + 1) {
        flush()
        out.push({ type: 'code', text: input.slice(i + 1, end) })
        i = end + 1
        continue
      }
    }
    // Strong **...**
    if (input.startsWith('**', i)) {
      const end = input.indexOf('**', i + 2)
      if (end > i + 2) {
        flush()
        out.push({ type: 'strong', children: parseMarkdownInlines(input.slice(i + 2, end)) })
        i = end + 2
        continue
      }
    }
    // Emphasis *...*
    if (input[i] === '*' && input[i + 1] !== '*') {
      const end = input.indexOf('*', i + 1)
      if (end > i + 1) {
        flush()
        out.push({ type: 'em', children: parseMarkdownInlines(input.slice(i + 1, end)) })
        i = end + 1
        continue
      }
    }
    // Link [text](href)
    if (input[i] === '[') {
      const closeBracket = input.indexOf(']', i + 1)
      if (closeBracket > i + 1 && input[closeBracket + 1] === '(') {
        const closeParen = input.indexOf(')', closeBracket + 2)
        if (closeParen > closeBracket + 2) {
          const text = input.slice(i + 1, closeBracket)
          const href = safeMarkdownHref(input.slice(closeBracket + 2, closeParen))
          flush()
          if (href) {
            out.push({ type: 'link', text, href })
          } else {
            out.push({ type: 'text', text })
          }
          i = closeParen + 1
          continue
        }
      }
    }
    buf += input[i]
    i++
  }
  flush()
  return out
}

export function parseMarkdown(source: string): MarkdownBlock[] {
  const lines = source.replace(/\r\n?|\u2028|\u2029/g, '\n').split('\n')
  const blocks: MarkdownBlock[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]!
    const trimmed = line.trim()
    if (!trimmed) {
      i++
      continue
    }

    // Fenced code block
    if (trimmed.startsWith('```')) {
      const language = trimmed.slice(3).trim().toLowerCase()
      const codeLines: string[] = []
      i++
      while (i < lines.length && !lines[i]!.trim().startsWith('```')) {
        codeLines.push(lines[i]!)
        i++
      }
      if (i < lines.length) i++
      blocks.push({ type: 'code', language, code: codeLines.join('\n') })
      continue
    }

    // Horizontal rule
    if (/^(?:-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      blocks.push({ type: 'hr' })
      i++
      continue
    }

    // Heading
    const heading = /^(#{1,4})\s+(.+)$/.exec(trimmed)
    if (heading) {
      blocks.push({
        type: 'heading',
        level: heading[1]!.length as 1 | 2 | 3 | 4,
        children: parseMarkdownInlines(heading[2]!),
      })
      i++
      continue
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = []
      while (i < lines.length && lines[i]!.trim().startsWith('>')) {
        quoteLines.push(lines[i]!.trim().replace(/^>\s?/, ''))
        i++
      }
      blocks.push({ type: 'blockquote', children: parseMarkdownInlines(quoteLines.join(' ')) })
      continue
    }

    // Unordered or ordered list
    const unordered = /^[-*+]\s+(.+)$/.exec(trimmed)
    const ordered = /^\d+\.\s+(.+)$/.exec(trimmed)
    if (unordered || ordered) {
      const isOrdered = !!ordered
      const items: MarkdownInline[][] = []
      const pattern = isOrdered ? /^\d+\.\s+(.+)$/ : /^[-*+]\s+(.+)$/
      while (i < lines.length) {
        const match = pattern.exec(lines[i]!.trim())
        if (!match) break
        items.push(parseMarkdownInlines(match[1]!))
        i++
      }
      blocks.push({ type: 'list', ordered: isOrdered, items })
      continue
    }

    // Paragraph
    const para: string[] = []
    while (
      i < lines.length &&
      lines[i]!.trim() !== '' &&
      !/^(?:```|#{1,4}\s|>|[-*+]\s|\d+\.\s|(?:-{3,}|\*{3,}|_{3,})$)/.test(lines[i]!.trim())
    ) {
      para.push(lines[i]!.trim())
      i++
    }
    if (para.length === 0) {
      para.push(trimmed)
      i++
    }
    blocks.push({ type: 'paragraph', children: parseMarkdownInlines(para.join(' ')) })
  }

  return blocks
}

export function applyMarkdownCommand(
  value: string,
  selectionStart: number,
  selectionEnd: number,
  command: 'bold' | 'italic' | 'code' | 'heading' | 'list' | 'link',
): { value: string; start: number; end: number } {
  const selected = value.slice(selectionStart, selectionEnd)
  const before = value.slice(0, selectionStart)
  const after = value.slice(selectionEnd)
  switch (command) {
    case 'bold': {
      const inner = selected || 'bold'
      return { value: `${before}**${inner}**${after}`, start: selectionStart + 2, end: selectionStart + 2 + inner.length }
    }
    case 'italic': {
      const inner = selected || 'italic'
      return { value: `${before}*${inner}*${after}`, start: selectionStart + 1, end: selectionStart + 1 + inner.length }
    }
    case 'code': {
      const inner = selected || 'code'
      return { value: `${before}\`${inner}\`${after}`, start: selectionStart + 1, end: selectionStart + 1 + inner.length }
    }
    case 'heading': {
      const inner = selected || 'Heading'
      const prefix = before && !before.endsWith('\n') ? '\n## ' : '## '
      const pos = before.length + prefix.length
      return { value: `${before}${prefix}${inner}${after}`, start: pos, end: pos + inner.length }
    }
    case 'list': {
      const inner = selected || 'List item'
      const prefix = before && !before.endsWith('\n') ? '\n- ' : '- '
      const pos = before.length + prefix.length
      return { value: `${before}${prefix}${inner}${after}`, start: pos, end: pos + inner.length }
    }
    case 'link': {
      const inner = selected || 'link text'
      const insertion = `[${inner}](https://example.com)`
      return { value: `${before}${insertion}${after}`, start: selectionStart + 1, end: selectionStart + 1 + inner.length }
    }
  }
}
