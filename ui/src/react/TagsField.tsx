import { useState, type KeyboardEvent } from 'react'
import type { Field } from '../shared/contracts.ts'
import { appendTags, normalizeTagList } from '../shared/extraFields.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

export function TagsField({
  id, field, value, disabled, errorId, placeholder, onChange,
}: {
  id: string
  field: Field
  value: unknown
  disabled: boolean
  errorId?: string
  placeholder?: string
  onChange: (next: string[]) => void
}) {
  const { t } = useLocale()
  const [draft, setDraft] = useState('')
  const tags = normalizeTagList(value)
  const maxItems = field.tags?.maxItems || field.maxItems || 0
  const maxLen = field.tags?.maxTagLength || 0
  const suggestions = field.tags?.suggestions ?? []
  const listId = suggestions.length ? `${id}-suggestions` : undefined
  const canAdd = !disabled && (!maxItems || tags.length < maxItems)

  function add(raw: string) {
    const next = appendTags(tags, raw, maxItems || undefined, maxLen || undefined)
    if (next.length !== tags.length) onChange(next)
    setDraft('')
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault()
      if (draft.trim()) add(draft)
    } else if (event.key === 'Backspace' && !draft && tags.length && !disabled) {
      onChange(tags.slice(0, -1))
    }
  }

  return (
    <div className="flint-tags-editor" aria-describedby={errorId}>
      {tags.length > 0 && (
        <div className="flint-tags-chips">
          {tags.map(tag => (
            <span key={tag} className="flint-tag-chip">
              <span>{tag}</span>
              {!disabled && (
                <button type="button" aria-label={`${t('Remove')} ${tag}`}
                  onClick={() => onChange(tags.filter(item => item !== tag))}>×</button>
              )}
            </span>
          ))}
        </div>
      )}
      <div className="flint-tags-input-row">
        <input id={id} type="text" list={listId} disabled={!canAdd}
          maxLength={maxLen || undefined} placeholder={placeholder || t('Add tag and press Enter')}
          value={draft} onKeyDown={onKeyDown} onChange={e => setDraft(e.currentTarget.value)} />
        <button type="button" className="flint-button flint-button-secondary"
          disabled={!canAdd || !draft.trim()} onClick={() => add(draft)}>
          {t('Add')}
        </button>
      </div>
      {listId && (
        <datalist id={listId}>
          {suggestions.filter(s => !tags.includes(s)).map(s => <option key={s} value={s} />)}
        </datalist>
      )}
    </div>
  )
}
