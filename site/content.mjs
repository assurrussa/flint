// GitHub, the website and the checks share the same Markdown and navigation.
import { existsSync, readFileSync, realpathSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path/posix'
import { fileURLToPath } from 'node:url'
import Slugger from 'github-slugger'
import MarkdownIt from 'markdown-it'

export const root = process.env.FLINT_MANUAL_SOURCE || fileURLToPath(new URL('../', import.meta.url))
export const contents = 'docs/index.md'
export const ruContents = 'docs/ru/index.md'
export const packages = 'reference/packages.md'
export const read = path => readFileSync(join(root, path), 'utf8')
const parser = new MarkdownIt({ html: true })

export function markdown(source) {
  const slugs = new Slugger()
  const headings = []
  const links = []
  const blocks = []
  const tokens = parser.parse(source, {})
  for (const [index, token] of tokens.entries()) {
    if (token.type === 'fence') {
      const [start, end] = token.map
      blocks.push({ start, end, language: token.info.trim(), code: token.content.trimEnd() })
    }
    if (token.type !== 'inline') continue
    const line = token.map?.[0] + 1
    const text = token.children.filter(part => ['text', 'code_inline'].includes(part.type))
      .map(part => part.content).join('')
    if (tokens[index - 1]?.type === 'heading_open') {
      const level = Number(tokens[index - 1].tag.slice(1))
      headings.push({ level, line, text, id: slugs.slug(text) })
    }
    for (const part of token.children) {
      if (part.type === 'link_open') links.push({ line, href: part.attrGet('href'), text })
      if (part.type === 'image') links.push({ line, href: part.attrGet('src'), image: true, text: part.content })
    }
  }
  return { headings, links, blocks }
}

// Resolve relative to the Markdown file, including GitHub's directory README links.
export function target(from, href, sourceRoot = root) {
  if (/^(https?:\/\/|mailto:)/.test(href)) return null
  const [path, fragment = ''] = href.split('#')
  const name = decodeURIComponent(path.split('?')[0])
  if (!href || /^\/|\\|^[\w-]+:/.test(name)) throw new Error('Use a relative file or an HTTPS URL')
  let file = name ? join(dirname(from), name) : from
  if (file === '..' || file.startsWith('../')) throw new Error('Outside repository')
  const absolute = join(sourceRoot, file)
  if (!existsSync(absolute)) throw new Error('Missing file')
  if (relative(sourceRoot, realpathSync(absolute)).startsWith('..')) throw new Error('Outside repository')
  const directory = statSync(absolute).isDirectory()
  if (directory && existsSync(join(absolute, 'README.md'))) file = join(file, 'README.md')
  return { file, fragment: decodeURIComponent(fragment), directory: directory && !file.endsWith('.md') }
}

function parseNavigation(indexFile, indexText) {
  const groups = []
  const pages = new Set([indexFile])
  const add = entry => {
    if (!entry || !entry.file.endsWith('.md') || entry.fragment) throw new Error('Use a local Markdown page')
    if (pages.has(entry.file)) throw new Error('Duplicate page in navigation: ' + entry.file)
    pages.add(entry.file)
    return entry.file
  }
  for (const line of indexText.split('\n')) {
    if (line.startsWith('## ')) groups.push({ title: line.slice(3), items: [] })
    if (!line.startsWith('- ')) continue
    const match = /^- \[([^\]]+)\]\(([^)]+)\)(?: — (.+))?$/.exec(line)
    if (!match || !groups.length) throw new Error('Invalid navigation entry: ' + line)
    const file = add(target(indexFile, match[2]))
    groups.at(-1).items.push({ title: match[1], summary: match[3] || '', file })
  }
  return { pages, groups, add }
}

export function catalog(index = read(contents)) {
  const { pages, groups, add } = parseNavigation(contents, index)
  if (!pages.has(packages) || groups.some(group => !group.items.length)) throw new Error('Incomplete navigation')
  const go = markdown(read(packages)).links.filter(link => link.href.startsWith('go/'))
    .map(link => ({ title: link.text, file: add(target(packages, link.href)) }))
  return { pages, groups, go }
}

export function ruCatalog(index) {
  if (index === undefined && !existsSync(join(root, ruContents))) return { pages: new Set(), groups: [] }
  const { pages, groups } = parseNavigation(ruContents, index ?? read(ruContents))
  if (!groups.length || groups.some(group => !group.items.length)) throw new Error('Incomplete Russian navigation')
  return { pages, groups }
}
