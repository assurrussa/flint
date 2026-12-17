import { useEffect, useMemo, useRef, useSyncExternalStore, type CSSProperties, type KeyboardEvent } from 'react'

import type { ChoiceValue } from '../shared/choiceSearch.ts'
import {
  buildVisibleTreeRows, createTreePicker, selectedTreeIds,
  type TreePickerProps as SharedTreePickerProps, type VisibleTreeRow,
} from '../shared/treePicker.ts'
import '../shared/treePicker.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export interface TreePickerProps extends SharedTreePickerProps {
  onChange: (value: ChoiceValue) => void
}

export function TreePicker({
  id, label, source, choices, value, multiple = false, leafOnly = false,
  maxItems, required, nullable, disabled, errorId, onChange,
}: TreePickerProps) {
  const { t } = useLocale()
  const controller = useMemo(() => createTreePicker(), [])
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  const rootRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const searchRef = useRef<HTMLInputElement>(null)
  const treeRef = useRef<HTMLUListElement>(null)

  useEffect(() => {
    controller.configure(source, choices ?? [])
  }, [controller, source, choices])

  useEffect(() => () => controller.dispose(), [controller])

  useEffect(() => {
    if (!state.open) return
    const onOutsideClick = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        controller.close()
      }
    }
    document.addEventListener('click', onOutsideClick)
    return () => document.removeEventListener('click', onOutsideClick)
  }, [controller, state.open])

  const selected = useMemo(() => selectedTreeIds(value, multiple), [value, multiple])
  const rows = useMemo(() => buildVisibleTreeRows(state, selected, multiple), [state, selected, multiple])

  function commitSelection(row: VisibleTreeRow) {
    if (disabled || !row.node.selectable) return
    const next = controller.selectNode(row.node, value, multiple, maxItems)
    if (next === undefined) return
    onChange(next)
    if (!multiple) closePicker()
  }

  function closePicker() {
    controller.close()
    triggerRef.current?.focus()
  }

  function focusRow(nodeId: string | undefined) {
    if (!nodeId) return
    controller.setActive(nodeId)
    requestAnimationFrame(() => {
      const el = treeRef.current?.querySelector<HTMLElement>(`[data-tree-id="${CSS.escape(nodeId)}"]`)
      el?.focus()
    })
  }

  function onTreeKeyDown(event: KeyboardEvent<HTMLUListElement>) {
    if (event.nativeEvent.isComposing || rows.length === 0) return
    const currentIndex = Math.max(0, rows.findIndex(r => r.node.id === state.activeId))
    const current = rows[currentIndex]
    switch (event.key) {
      case 'ArrowDown': {
        event.preventDefault()
        const next = rows[Math.min(rows.length - 1, currentIndex + 1)]
        focusRow(next?.node.id)
        return
      }
      case 'ArrowUp': {
        event.preventDefault()
        const prev = rows[Math.max(0, currentIndex - 1)]
        focusRow(prev?.node.id)
        return
      }
      case 'Home':
        event.preventDefault()
        focusRow(rows[0]?.node.id)
        return
      case 'End':
        event.preventDefault()
        focusRow(rows[rows.length - 1]?.node.id)
        return
      case 'ArrowRight':
        if (!current) return
        event.preventDefault()
        if (current.node.hasChildren && !current.expanded) {
          void controller.toggleExpand(current.node.id)
        } else if (current.expanded && rows[currentIndex + 1]?.level === current.level + 1) {
          focusRow(rows[currentIndex + 1].node.id)
        }
        return
      case 'ArrowLeft':
        if (!current) return
        event.preventDefault()
        if (current.expanded) {
          void controller.toggleExpand(current.node.id)
        } else if (current.node.parentId) {
          focusRow(current.node.parentId)
        }
        return
      case 'Enter':
      case ' ':
        if (!current) return
        event.preventDefault()
        if (current.node.selectable) {
          commitSelection(current)
        } else if (current.node.hasChildren) {
          void controller.toggleExpand(current.node.id)
        }
        return
      case 'Escape':
        event.preventDefault()
        event.stopPropagation()
        closePicker()
        return
    }
  }

  const labelFor = (itemId: string) =>
    state.labels[itemId] ?? choices?.find(c => c.value === itemId)?.label ?? itemId

  return (
    <div ref={rootRef} className="flint-tree-picker" data-tree-picker={id}>
      <div className="flint-tree-picker-control">
        <div className="flint-tree-picker-chips">
          {selected.length === 0 ? (
            <span className="flint-tree-status">{t('No selection')}</span>
          ) : selected.map(itemId => (
            <span key={itemId} className="flint-tree-picker-chip" data-tree-chip={itemId}>
              <span>{labelFor(itemId)}</span>
              {!disabled && (multiple || (!required && nullable !== false)) && (
                <button
                  type="button"
                  className="flint-tree-picker-chip-remove"
                  aria-label={t('Remove {name}', { name: labelFor(itemId) })}
                  onClick={() => onChange(controller.removeId(itemId, value, multiple))}
                >
                  <Icon name="close" />
                </button>
              )}
            </span>
          ))}
        </div>
        <button
          id={id}
          ref={triggerRef}
          type="button"
          className="flint-tree-picker-trigger"
          disabled={disabled || !source}
          aria-expanded={state.open}
          aria-controls={`${id}-tree`}
          aria-invalid={errorId ? true : undefined}
          aria-describedby={errorId}
          onClick={() => {
            if (state.open) controller.close()
            else {
              void controller.open()
              requestAnimationFrame(() => searchRef.current?.focus())
            }
          }}
        >
          {state.open ? t('Close tree') : t('Browse tree')}
        </button>
      </div>

      {state.open && (
        <div className="flint-tree-picker-popover" data-tree-popover={id}>
          <input
            ref={searchRef}
            type="search"
            className="flint-tree-picker-search"
            aria-label={t('Search {label}', { label })}
            placeholder={t('Search tree')}
            value={state.term}
            onChange={event => controller.setTerm(event.currentTarget.value)}
            onKeyDown={event => {
              if (event.key === 'Escape') {
                event.preventDefault()
                event.stopPropagation()
                closePicker()
              } else if (event.key === 'ArrowDown' && rows.length > 0) {
                event.preventDefault()
                focusRow(rows[0].node.id)
              }
            }}
          />

          {state.error && <p className="flint-field-error" role="alert">{t(state.error)}</p>}
          {(state.loadingRoots || state.searching) && <p className="flint-tree-status" role="status">{t('Loading...')}</p>}

          {!state.loadingRoots && !state.searching && rows.length === 0 && !state.error && (
            <p className="flint-tree-status" role="status">{t('No matching items.')}</p>
          )}

          {rows.length > 0 && (
            <ul
              ref={treeRef}
              id={`${id}-tree`}
              className="flint-tree-list"
              role="tree"
              aria-label={label}
              aria-multiselectable={multiple || undefined}
              onKeyDown={onTreeKeyDown}
            >
              {rows.map(row => {
                const isActive = state.activeId === row.node.id || (!state.activeId && rows[0]?.node.id === row.node.id)
                const checkState = row.selected ? 'checked' : row.indeterminate ? 'indeterminate' : 'unchecked'
                return (
                  <li
                    key={row.node.id}
                    role="treeitem"
                    tabIndex={isActive ? 0 : -1}
                    data-tree-id={row.node.id}
                    data-active={isActive ? 'true' : undefined}
                    data-selectable={row.node.selectable ? 'true' : 'false'}
                    data-disabled={!row.node.selectable ? 'true' : undefined}
                    aria-level={row.level}
                    aria-expanded={row.node.hasChildren && state.term.trim() === '' ? row.expanded : undefined}
                    aria-selected={row.node.selectable ? row.selected : undefined}
                    aria-disabled={(!row.node.selectable && !row.node.hasChildren) || undefined}
                    className="flint-tree-row"
                    style={{ '--flint-tree-level': row.level } as CSSProperties}
                    onFocus={() => controller.setActive(row.node.id)}
                    onClick={() => {
                      controller.setActive(row.node.id)
                      if (row.node.selectable) commitSelection(row)
                      else if (row.node.hasChildren && state.term.trim() === '') void controller.toggleExpand(row.node.id)
                    }}
                  >
                    {row.node.hasChildren && state.term.trim() === '' ? (
                      <button
                        type="button"
                        tabIndex={-1}
                        className="flint-tree-toggle"
                        data-tree-toggle={row.node.id}
                        data-expanded={row.expanded ? 'true' : undefined}
                        aria-label={row.expanded ? t('Collapse {name}', { name: row.node.label }) : t('Expand {name}', { name: row.node.label })}
                        onClick={event => {
                          event.stopPropagation()
                          void controller.toggleExpand(row.node.id)
                        }}
                      >
                        <Icon name="chevron" />
                      </button>
                    ) : (
                      <span className="flint-tree-spacer" aria-hidden="true" />
                    )}

                    {multiple && (
                      <span className="flint-tree-check" data-state={checkState} aria-hidden="true">
                        {row.selected ? '✓' : row.indeterminate ? '−' : ''}
                      </span>
                    )}

                    <span className="flint-tree-label">
                      <span>{row.node.label}</span>
                      {row.node.path && row.node.path.length > 0 && (
                        <span className="flint-tree-path">{row.node.path.join(' / ')}</span>
                      )}
                    </span>

                    {row.loading && <span className="flint-tree-status">…</span>}
                    {!row.node.selectable && row.node.disabledReason && <span className="flint-tree-status">{row.node.disabledReason}</span>}
                    {leafOnly && row.node.hasChildren && !row.node.selectable && !row.node.disabledReason && (
                      <span className="flint-tree-status">{t('Branch')}</span>
                    )}
                  </li>
                )
              })}
            </ul>
          )}

          {state.truncated && (
            <p className="flint-tree-status">{t('More items exist. Narrow your search to see others.')}</p>
          )}
        </div>
      )}
    </div>
  )
}
