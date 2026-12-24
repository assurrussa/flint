import { useId } from 'react'

import type { ChoiceSource } from '../shared/choiceSearch.ts'
import type { EditorValue, Field, FieldChoice, Values } from '../shared/contracts.ts'
import { EditorField } from './EditorField.tsx'

export interface FieldRendererProps {
  field: Field
  value?: EditorValue
  choices?: FieldChoice[]
  searchUrl?: ChoiceSource
  record?: Values
  error?: string
  disabled?: boolean
  allowEmptySelection?: boolean
  prefix?: string
  onChange: (value: EditorValue) => void
}

/**
 * Public field renderer for custom admin pages, exposing Flint's built-in
 * editors (text, select, date, color, tags, keyvalue, markdown, code, json_repeater, etc.)
 * without requiring resource-form internals.
 */
export function FieldRenderer({
  field,
  value,
  choices,
  searchUrl,
  record,
  error,
  disabled = false,
  allowEmptySelection = true,
  prefix,
  onChange,
}: FieldRendererProps) {
  const autoPrefix = useId()
  return (
    <EditorField
      prefix={prefix ?? `${autoPrefix}-`}
      field={field}
      record={record}
      previewAside={false}
      choices={choices}
      allowEmptySelection={allowEmptySelection}
      searchUrl={searchUrl}
      value={value}
      error={error}
      disabled={disabled}
      readOnlyFile={false}
      onChange={onChange}
      onFile={() => {}}
      onAdopt={() => {}}
      onRetry={() => {}}
      toggleRemoval={() => {}}
    />
  )
}
