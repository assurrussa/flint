import { useEffect, useState } from 'react'
import type { EditorValue, FieldChoice } from '../shared/contracts.ts'
import type { ChoiceSource } from '../shared/choiceSearch.ts'
import { createChoicePicker, initialChoicePicker, pickerLabel, pickerOptions, revealChoice } from '../shared/choiceSearch.ts'
import { useLocale } from './locale.ts'

export function ChoicePicker({ id, url, choices, value, required, nullable, disabled, errorID, change }: {
  id: string
  url: ChoiceSource
  choices: FieldChoice[]
  value?: EditorValue
  required: boolean
  nullable: boolean
  disabled: boolean
  errorID?: string
  change: (value: EditorValue) => void
}) {
  const { t } = useLocale()
  const [state, publish] = useState(initialChoicePicker)
  const [picker] = useState(() => createChoicePicker(publish))
  useEffect(() => {
    picker.close()
    return () => picker.cancel()
  }, [picker, url])
  const open = state.query !== undefined && !disabled
  const label = pickerLabel(state, choices, value)
  const options = pickerOptions(state, choices, nullable && !required && value != null ? t('No selection') : undefined)
  const listID = id + '-choices'
  useEffect(() => revealChoice(listID, state.index), [listID, state.index])
  const pick = (choice: FieldChoice) => { picker.select(choice); change(choice.value || null) }
  const notice = state.status === 'loading' ? t('Searching options…') : state.status === 'error'
    ? t('Could not search options.') : !options.length ? t('No matching options.') : ''

  return <div className="flint-choice-picker">
    <input id={id} role="combobox" type="text" maxLength={100} autoComplete="off"
      aria-autocomplete="list" aria-controls={listID} aria-expanded={open}
      aria-activedescendant={open && options[state.index] ? listID + '-' + state.index : undefined}
      aria-required={required} aria-invalid={!!errorID} aria-describedby={errorID} disabled={disabled}
      value={open ? state.query : label} placeholder={(open ? label : '') || t('Search options')}
      onFocus={() => picker.open()} onClick={() => picker.open()} onBlur={() => picker.close()}
      onChange={event => picker.search(url, event.currentTarget.value)}
      onKeyDown={event => {
        if (event.nativeEvent.isComposing) return
        if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
          event.preventDefault()
          picker.open()
          picker.move(event.key === 'ArrowDown' ? 1 : -1, options.length)
        } else if (open && event.key === 'Escape') {
          event.preventDefault()
          event.stopPropagation()
          picker.close()
        } else if (open && event.key === 'Enter') {
          event.preventDefault()
          const choice = options[state.index]
          if (choice) pick(choice)
        }
      }} />
    <div className="flint-choice-popup" hidden={!open}>
      <ul id={listID} role="listbox" aria-labelledby={id + '-label'}>
        {options.map((choice, index) => <li key={choice.value} id={listID + '-' + index} role="option"
          aria-selected={choice.value === (value ?? '')} data-active={index === state.index}
          onMouseDown={event => event.preventDefault()} onClick={() => pick(choice)}>{choice.label}</li>)}
      </ul>
      {notice && <p role="status">{notice}</p>}
    </div>
  </div>
}
