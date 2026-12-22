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
  const { open, inputDisabled, label, selection, options, notice, hint, add, remove, active } = pickerView(state, props, value, language)
  useEffect(() => () => picker.dispose(), [picker])
  useEffect(() => {
    picker.close()
    return () => picker.cancel()
  }, [picker, source, inputDisabled])
  useLayoutEffect(() => picker.sync(value, choices, resolve, source), [picker, value, choices, resolve, source])
  const listID = id + '-choices'
  useEffect(() => revealChoice(listID, active), [listID, active])
  const pick = (choice: FieldChoice, query = state.query) => {
    if (state.creating || inputDisabled) return
    const select = (item: FieldChoice) => { picker.select(item); onChange(add(item)) }
    if (!choice.value && props.tagCreate) void picker.create(props.tagCreate, query?.trim() ?? '', select)
    else select(choice)
  }

  return <div className="flint-choice-picker">
    {!!selection.length && <div className="flint-choice-selection">
      {selection.map(item => <button type="button" key={item.value} disabled={disabled || state.creating}
        aria-label={t('Remove {name}', { name: item.label })}
        onClick={() => { onChange(remove(item.value)); input.current?.focus() }}>
        {item.label}<span aria-hidden="true">×</span>
      </button>)}
      <button type="button" className="flint-choice-clear" disabled={disabled || state.creating}
          onClick={() => { onChange([]); input.current?.focus() }}>{t('Clear all')}</button>
    </div>}
    {hint && <div className="flint-field-hint" id={id + '-minimum'}>{hint}</div>}
    {state.lookupFailed && <div className="flint-field-error" role="alert">{t('Could not load selected options.')}</div>}
    {state.createFailed && <div className="flint-field-error" role="alert">{t('Could not create the option.')}</div>}
    <input ref={input} id={id} role="combobox" type="text" maxLength={100} autoComplete="off"
      aria-label={props.label} aria-autocomplete={props.listOnly ? 'none' : 'list'} aria-controls={listID} aria-expanded={open}
      aria-busy={state.creating} readOnly={props.listOnly || state.creating}
      aria-activedescendant={open && options[active] ? listID + '-' + active : undefined}
      aria-required={required || !!props.minItems} aria-invalid={!!errorId} disabled={inputDisabled}
      aria-describedby={[errorId, hint && id + '-minimum'].filter(Boolean).join(' ') || undefined}
      value={open ? state.query : label} placeholder={(open ? label : '') || props.placeholder || t(props.listOnly ? 'Select options' : 'Search options')}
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
        } else if ((open || props.multiple) && event.key === 'Enter') {
          event.preventDefault()
          if (!open) { picker.open(); return }
          picker.enter(current => {
            const view = pickerView(current, props, value, language)
            const choice = view.options[view.active]
            if (choice) pick(choice, current.query)
          })
        }
      }} />
    <div className="flint-choice-popup" hidden={!open}>
      <ul id={listID} role="listbox" aria-label={props.label || t('Search options')}>
        {options.map((choice, index) => <li key={choice.value} id={listID + '-' + index} role="option"
          aria-selected={choice.value === (value ?? '')} data-active={index === active}
          onMouseDown={event => event.preventDefault()} onClick={() => pick(choice)}>{choice.label}</li>)}
      </ul>
      {notice && <p role="status">{notice}</p>}
    </div>
  </div>
}
