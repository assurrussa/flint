import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { insertCodeTab, tokenizeCode } from '../shared/code.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

export function CodeEditor({
  id, value, language = '', lineNumbers = true, rows = 8, disabled, required, errorId, placeholder, onChange,
}: {
  id: string
  value: string
  language?: string
  lineNumbers?: boolean
  rows?: number
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
  onChange: (value: string) => void
}) {
  const { t } = useLocale()
  const [copied, setCopied] = useState(false)
  const [highlight, setHighlight] = useState(false)
  const areaRef = useRef<HTMLTextAreaElement>(null)
  const lineCount = Math.max(rows, value.split('\n').length)
  const tokenized = useMemo(() => highlight ? tokenizeCode(value, language) : [], [highlight, value, language])

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Tab' || disabled) return
    event.preventDefault()
    const el = event.currentTarget
    const next = insertCodeTab(value, el.selectionStart, el.selectionEnd)
    onChange(next.value)
    requestAnimationFrame(() => el.setSelectionRange(next.cursor, next.cursor))
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {}
  }

  return (
    <div className="flint-code-editor">
      <div className="flint-code-header">
        <span>{language ? language.toUpperCase() : 'TEXT'}</span>
        <div>
          <button type="button" className="flint-md-btn" aria-pressed={highlight} onClick={() => setHighlight(v => !v)}>
            {t('Highlight')}
          </button>
          <button type="button" className="flint-md-btn" onClick={() => void copy()}>
            {copied ? t('Copied') : t('Copy')}
          </button>
        </div>
      </div>
      <div className="flint-code-stage">
        {lineNumbers && (
          <div className="flint-code-gutter" aria-hidden="true">
            {Array.from({ length: lineCount }, (_, idx) => <div key={idx}>{idx + 1}</div>)}
          </div>
        )}
        <textarea ref={areaRef} id={id} className="flint-code-textarea" rows={rows} spellCheck={false}
          disabled={disabled} required={required} aria-describedby={errorId} placeholder={placeholder}
          value={value} onKeyDown={onKeyDown} onChange={e => onChange(e.currentTarget.value)} />
      </div>
      {highlight && (
        <pre className="flint-code-preview">
          <code>
            {tokenized.map((line, lineIdx) => (
              <div key={lineIdx}>
                {line.length ? line.map((tok, i) => (
                  <span key={i} className={tok.kind === 'plain' ? undefined : `flint-tok-${tok.kind}`}>{tok.text}</span>
                )) : '\n'}
              </div>
            ))}
          </code>
        </pre>
      )}
    </div>
  )
}
export default CodeEditor
