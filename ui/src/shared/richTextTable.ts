import { Extension, Node, type Editor, type JSONContent } from '@tiptap/core'
import type { Command } from '@tiptap/pm/state'
import { TextSelection } from '@tiptap/pm/state'
import {
  addColumnAfter, addRowAfter, deleteColumn, deleteRow, deleteTable, goToNextCell,
  isInTable, selectedRect, tableEditing,
} from '@tiptap/pm/tables'
import { richTextIcon, richTextLabel } from './richTextToolbar.ts'
import type { richTextFormattingLabels } from './richTextFormattingLabels.ts'

const cellAttrs = { colspan: 1, rowspan: 1, colwidth: null } as const
const roles: Readonly<Record<string, string>> = { table: 'table', tableRow: 'row', tableCell: 'cell', tableHeader: 'header_cell' }
const maxColumns = 12

function cell(name: 'tableCell' | 'tableHeader', tag: 'td' | 'th') {
  return Node.create({
    name,
    content: 'paragraph+',
    isolating: true,
    addAttributes: () => Object.fromEntries(Object.entries(cellAttrs).map(([key, value]) => [key, { default: value, rendered: false }])),
    parseHTML: () => [{ tag }],
    renderHTML: () => tag === 'th' ? [tag, { scope: 'col' }, 0] : [tag, 0],
  })
}

export const richTextTableNodes = [
  Node.create({
    name: 'table',
    group: 'block',
    content: 'tableRow+',
    isolating: true,
    parseHTML: () => [{ tag: 'table' }],
    renderHTML: () => ['div', { class: 'flint-richtext-table-wrap' }, ['table', ['tbody', 0]]],
  }),
  Node.create({
    name: 'tableRow',
    content: '(tableHeader | tableCell)+',
    parseHTML: () => [{ tag: 'tr' }],
    renderHTML: () => ['tr', 0],
  }),
  cell('tableCell', 'td'),
  cell('tableHeader', 'th'),
  Extension.create({
    name: 'flintTableEditing',
    extendNodeSchema: ({ name }) => roles[name] ? { tableRole: roles[name] } : {},
    addProseMirrorPlugins: () => [tableEditing()],
    addKeyboardShortcuts() {
      const move = (direction: 1 | -1) => this.editor.isEditable &&
        goToNextCell(direction)(this.editor.state, this.editor.view.dispatch)
      return {
        Tab: () => move(1),
        'Shift-Tab': () => move(-1),
        'Mod-Enter': () => this.editor.isEditable && leaveTable(this.editor),
      }
    },
  }),
]

export function withoutTableDefaults(node: JSONContent): JSONContent {
  if ((node.type === 'tableCell' || node.type === 'tableHeader') && node.attrs &&
    Object.keys(node.attrs).length === 3 && node.attrs.colspan === 1 && node.attrs.rowspan === 1 && node.attrs.colwidth === null) {
    delete node.attrs
  }
  node.content?.forEach(withoutTableDefaults)
  return node
}

function leaveTable(editor: Editor) {
  const { selection, schema, tr } = editor.state
  if (!isInTable(editor.state)) return false
  const at = selection.$anchor.after(1)
  const next = tr.doc.nodeAt(at)
  if (next?.type !== schema.nodes.paragraph || next.content.size !== 0) {
    tr.insert(at, schema.nodes.paragraph.create())
  }
  editor.view.dispatch(tr.setSelection(TextSelection.create(tr.doc, at + 1)).scrollIntoView())
  return true
}

function insertTable(editor: Editor, columns: number) {
  const { schema, selection, doc, tr } = editor.state
  const { table, tableRow, tableHeader, tableCell, paragraph } = schema.nodes
  if (isInTable(editor.state) || editor.isActive('codeBlock')) return
  const at = selection.$to.depth ? selection.$to.after(1) : selection.to
  const block = table.createChecked(null, [tableHeader, tableCell, tableCell].map(type =>
    tableRow.createChecked(null, Array.from({ length: columns }, () => type.createChecked(null, paragraph.create()))),
  ))
  tr.insert(at, at === doc.content.size ? [block, paragraph.create()] : block)
  tr.setSelection(TextSelection.create(tr.doc, at + 4))
  editor.view.dispatch(tr.scrollIntoView())
  editor.commands.focus()
}

// ProseMirror treats a header-only table as a header column on every edge.
// Preserve the first row's header type when adding a column to that edge.
const appendColumn: Command = (state, dispatch) => {
  const rect = selectedRect(state)
  const preserveHeaders = rect.table.firstChild?.firstChild?.type.name === 'tableHeader'
  return addColumnAfter(state, dispatch && (tr => {
    if (preserveHeaders) {
      const row = tr.doc.nodeAt(rect.tableStart)
      row?.forEach((item, offset) => {
        if (item.type.name !== 'tableHeader') {
          tr.setNodeMarkup(rect.tableStart + 1 + offset, state.schema.nodes.tableHeader)
        }
      })
    }
    dispatch(tr)
  }))
}

type Labels = ReturnType<typeof richTextFormattingLabels>['table']

export function richTextTablePicker(editor: () => Editor, labels: () => Labels) {
  const dialog = document.createElement('dialog')
  dialog.className = 'flint-richtext-picker flint-richtext-table-dialog'
  const trigger = document.createElement('button')
  trigger.type = 'button'
  trigger.setAttribute('aria-haspopup', 'dialog')
  richTextIcon(trigger, 'table')
  trigger.addEventListener('pointerdown', event => event.preventDefault())
  trigger.addEventListener('click', () => {
    const current = editor()
    if (!current.isEditable || current.isActive('codeBlock') || dialog.open) return
    const names = labels()
    const heading = document.createElement('h2')
    const actions = document.createElement('div')
    actions.className = 'flint-richtext-table-actions'
    const editable = isInTable(current.state)
    heading.textContent = editable ? names.edit : names.insert
    dialog.setAttribute('aria-label', heading.textContent)
    const action = (name: string, run: () => void, disabled = false) => {
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'flint-button flint-button-secondary'
      button.textContent = name
      button.disabled = disabled
      button.addEventListener('click', () => { dialog.close(); if (current.isEditable) run() })
      actions.append(button)
    }
    const command = (fn: Command) => () => {
      if (fn(current.state, current.view.dispatch)) current.commands.focus()
    }
    if (editable) {
      const rect = selectedRect(current.state)
      action(names.addRow, command(addRowAfter))
      action(names.addColumn, command(appendColumn), rect.map.width >= maxColumns)
      action(names.deleteRow, command(deleteRow), rect.bottom - rect.top === rect.map.height)
      action(names.deleteColumn, command(deleteColumn), rect.right - rect.left === rect.map.width)
      action(names.deleteTable, command(deleteTable))
    } else {
      action(names.three, () => insertTable(current, 3))
      action(names.four, () => insertTable(current, 4))
    }
    action(names.close, () => trigger.focus())
    dialog.replaceChildren(heading, actions)
    dialog.showModal()
  })
  return { trigger, dialog, update(hidden: boolean, disabled: boolean) {
    const current = editor()
    const editable = isInTable(current.state)
    const names = labels()
    trigger.hidden = hidden
    trigger.disabled = disabled || current.isActive('codeBlock')
    richTextLabel(trigger, editable ? names.edit : names.insert)
    if (dialog.open && (hidden || trigger.disabled)) dialog.close()
  } }
}
