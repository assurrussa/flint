import { Fragment, useMemo, useRef, useState } from 'react'
import {
  applyMarkdownCommand, parseMarkdown, type MarkdownBlock, type MarkdownInline,
} from '../shared/markdown.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

function renderInlines(nodes: MarkdownInline[]) {
  return nodes.map((node, idx) => {
    switch (node.type) {
      case 'text': return <Fragment key={idx}>{node.text}</Fragment>
      case 'code': return <code key={idx}>{node.text}</code>
      case 'strong': return <strong key={idx}>{renderInlines(node.children)}</strong>
      case 'em': return <em key={idx}>{renderInlines(node.children)}</em>
      case 'link': return <a key={idx} href={node.href} target="_blank" rel="noopener noreferrer">{node.text}</a>
    }
  })
}

function renderBlock(block: MarkdownBlock, idx: number) {
  switch (block.type) {
    case 'heading': {
      const Tag = `h${block.level}` as 'h1' | 'h2' | 'h3' | 'h4'
      return <Tag key={idx}>{renderInlines(block.children)}</Tag>
    }
    case 'paragraph': return <p key={idx}>{renderInlines(block.children)}</p>
    case 'blockquote': return <blockquote key={idx}>{renderInlines(block.children)}</blockquote>
    case 'code': return <pre key={idx}><code>{block.code}</code></pre>
    case 'hr': return <hr key={idx} />
    case 'list': {
      const ListTag = block.ordered ? 'ol' : 'ul'
      return <ListTag key={idx}>{block.items.map((item, i) => <li key={i}>{renderInlines(item)}</li>)}</ListTag>
    }
  }
}

export function MarkdownEditor({
  id, value, disabled, required, errorId, placeholder, onChange,
}: {
  id: string
  value: string
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
  onChange: (value: string) => void
}) {
  const { t } = useLocale()
  const [mode, setMode] = useState<'write' | 'split' | 'preview'>('write')
  const areaRef = useRef<HTMLTextAreaElement>(null)
  const blocks = useMemo(() => mode === 'write' ? [] : parseMarkdown(value), [mode, value])

  function runCommand(cmd: 'bold' | 'italic' | 'code' | 'heading' | 'list' | 'link') {
    const el = areaRef.current
    const start = el?.selectionStart ?? value.length
    const end = el?.selectionEnd ?? value.length
    const next = applyMarkdownCommand(value, start, end, cmd)
    onChange(next.value)
    requestAnimationFrame(() => {
      el?.focus()
      el?.setSelectionRange(next.start, next.end)
    })
  }

  return (
    <div className="flint-md-editor">
      <div className="flint-md-toolbar">
        <div className="flint-md-tools">
          <button type="button" className="flint-md-btn" aria-label={t('Bold')} title={t('Bold')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('bold')}>B</button>
          <button type="button" className="flint-md-btn" aria-label={t('Italic')} title={t('Italic')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('italic')}>I</button>
          <button type="button" className="flint-md-btn" aria-label={t('Heading')} title={t('Heading')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('heading')}>H2</button>
          <button type="button" className="flint-md-btn" aria-label={t('List')} title={t('List')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('list')}>•</button>
          <button type="button" className="flint-md-btn" aria-label={t('Code')} title={t('Code')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('code')}>{'</>'}</button>
          <button type="button" className="flint-md-btn" aria-label={t('Link')} title={t('Link')} disabled={disabled || mode === 'preview'} onClick={() => runCommand('link')}>{t('Link')}</button>
        </div>
        <div className="flint-md-modes" role="group" aria-label={t('Preview mode')}>
          {(['write', 'split', 'preview'] as const).map(item => (
            <button key={item} type="button" className="flint-md-btn" aria-pressed={mode === item} onClick={() => setMode(item)}>
              {t(item === 'write' ? 'Write' : item === 'split' ? 'Split' : 'Preview')}
            </button>
          ))}
        </div>
      </div>
      <div className="flint-md-body" data-mode={mode}>
        {mode !== 'preview' && (
          <textarea ref={areaRef} id={id} className="flint-md-textarea" disabled={disabled} required={required}
            aria-invalid={errorId ? true : undefined}
            aria-describedby={errorId} placeholder={placeholder} value={value}
            onChange={e => onChange(e.currentTarget.value)} />
        )}
        {mode !== 'write' && (
          <div className="flint-md-preview" aria-label={t('Preview')}>
            {blocks.length ? blocks.map(renderBlock) : <p>{t('Nothing to preview.')}</p>}
          </div>
        )}
      </div>
    </div>
  )
}
export default MarkdownEditor
