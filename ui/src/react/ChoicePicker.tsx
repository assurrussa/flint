import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { FieldChoice } from '../shared/contracts.ts'
import type { ChoicePickerProps, ChoiceValue } from '../shared/choiceSearch.ts'
import { createChoicePicker, initialChoicePicker, pickerView, revealChoice } from '../shared/choiceSearch.ts'
import { useLocale } from './locale.ts'

export function ChoicePicker(props: ChoicePickerProps & { value?: ChoiceValue, onChange: (value: ChoiceValue) => void }) {
  const { id, source, choices, resolve, value, required, disabled, errorId, onChange } = props
  const { language, t } = useLocale()
  const input = useRef<HTMLInputElement>(null)
  const [state, publish] = useState(initialChoicePicker)
  const [picker] = useState(() => createChoicePicker(publish))
  const { open, inputDisabled, label, selection, options, notice, hint, add, remove } = pickerView(state, props, value, language)
  useEffect(() => {
    picker.close()
    return () => picker.cancel()
  }, [picker, source, inputDisabled])
  useLayoutEffect(() => picker.sync(value, choices, resolve, source), [picker, value, choices, resolve, source])
  const listID = id + '-choices'
  useEffect(() => revealChoice(listID, state.index), [listID, state.index])
  const pick = (choice: FieldChoice) => { picker.select(choice); onChange(add(choice)) }

  return <div className="flint-choice-picker">
    {!!selection.length && <div className="flint-choice-selection">
      {selection.map(item => <button type="button" key={item.value} disabled={disabled}
        aria-label={t('Remove {name}', { name: item.label })}
        onClick={() => { onChange(remove(item.value)); input.current?.focus() }}>
        {item.label}<span aria-hidden="true">×</span>
      </button>)}
    </div>}
    {hint && <div className="flint-field-hint" id={id + '-minimum'}>{hint}</div>}
    {state.lookupFailed && <div className="flint-field-error" role="alert">{t('Could not load selected options.')}</div>}
    <input ref={input} id={id} role="combobox" type="text" maxLength={100} autoComplete="off"
      aria-label={props.label} aria-autocomplete="list" aria-controls={listID} aria-expanded={open}
      aria-activedescendant={open && options[state.index] ? listID + '-' + state.index : undefined}
      aria-required={required || !!props.minItems} aria-invalid={!!errorId} disabled={inputDisabled}
      aria-describedby={[errorId, hint && id + '-minimum'].filter(Boolean).join(' ') || undefined}
      value={open ? state.query : label} placeholder={(open ? label : '') || t('Search options')}
      onFocus={() => picker.open()} onClick={() => picker.open()} onBlur={() => picker.close()}
      onChange={event => picker.search(source, event.currentTarget.value)}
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
      <ul id={listID} role="listbox" aria-label={props.label || t('Search options')}>
        {options.map((choice, index) => <li key={choice.value} id={listID + '-' + index} role="option"
          aria-selected={choice.value === (value ?? '')} data-active={index === state.index}
          onMouseDown={event => event.preventDefault()} onClick={() => pick(choice)}>{choice.label}</li>)}
      </ul>
      {notice && <p role="status">{notice}</p>}
    </div>
  </div>
}
