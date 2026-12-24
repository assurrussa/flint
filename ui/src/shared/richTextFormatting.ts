import { Mark, Node } from '@tiptap/core'
import {
  headingLevels,
  parseRichTextBlocks,
  type RichTextDisplayBlock,
  type RichTextInlineRun,
  validateRichTextLinkHref,
} from './richTextLinks.ts'

export {
  headingLevels,
  parseRichTextBlocks,
  type RichTextDisplayBlock,
  type RichTextInlineRun,
  validateRichTextLinkHref,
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
