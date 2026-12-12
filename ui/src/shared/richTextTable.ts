import { Extension, Node, type Editor, type JSONContent } from '@tiptap/core'
import type { Node as ProseMirrorNode } from '@tiptap/pm/model'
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
// Match the server's limits for the whole RichText document, not a table-only cap.
const maxNodes = 1000
const maxBytes = 32 * 1024

function withinDocumentBudget(doc: ProseMirrorNode) {
  let nodes = 1 // The document root counts as a node.
  doc.descendants(node => { nodes += 1 + node.marks.length })
  if (nodes > maxNodes) return false
  // Go's JSON encoder also escapes these characters when saving the document.
  const json = JSON.stringify(withoutTableDefaults(doc.toJSON())).replace(/[<>&\u2028\u2029]/g, char =>
    '\\u' + char.charCodeAt(0).toString(16).padStart(4, '0'),
  )
  return new TextEncoder().encode(json).length <= maxBytes
}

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

function insertTable(editor: Editor, rows: number, columns: number) {
  const { schema, selection, doc, tr } = editor.state
  const { table, tableRow, tableHeader, tableCell, paragraph } = schema.nodes
  if (isInTable(editor.state) || editor.isActive('codeBlock')) return false
  if (!Number.isSafeInteger(rows) || !Number.isSafeInteger(columns) || rows < 1 || columns < 1 ||
    2 + rows + 2 * rows * columns > maxNodes) return false
  const at = selection.$to.depth ? selection.$to.after(1) : selection.to
  const block = table.createChecked(null, Array.from({ length: rows }, (_, row) => {
    const type = row === 0 ? tableHeader : tableCell
    return tableRow.createChecked(null, Array.from({ length: columns }, () => type.createChecked(null, paragraph.create())))
  }))
  tr.insert(at, at === doc.content.size ? [block, paragraph.create()] : block)
  if (!withinDocumentBudget(tr.doc)) return false
  tr.setSelection(TextSelection.create(tr.doc, at + 4))
  editor.view.dispatch(tr.scrollIntoView())
  return true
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
  // Dismissed dimension controls must not participate in parent form validation.
  dialog.addEventListener('close', () => { if (!dialog.open) dialog.replaceChildren() })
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
      button.addEventListener('click', () => { if (current.isEditable) run() })
      actions.append(button)
    }
    const error = document.createElement('p')
    error.className = 'flint-field-error'
    error.setAttribute('role', 'status')
    error.hidden = true
    const showLimit = () => { error.textContent = names.limit; error.hidden = false }
    const command = (fn: Command, grow = false) => () => {
      fn(current.state, tr => {
        if (grow && !withinDocumentBudget(tr.doc)) { showLimit(); return }
        dialog.close()
        current.view.dispatch(tr)
        current.view.focus()
      })
    }
    const size = document.createElement('div')
    let focusOnOpen: HTMLInputElement | undefined
    if (editable) {
      const rect = selectedRect(current.state)
      action(names.addRow, command(addRowAfter, true))
      action(names.addColumn, command(appendColumn, true))
      action(names.deleteRow, command(deleteRow), rect.bottom - rect.top === rect.map.height)
      action(names.deleteColumn, command(deleteColumn), rect.right - rect.left === rect.map.width)
      action(names.deleteTable, command(deleteTable))
    } else {
      const fields = document.createElement('div')
      fields.className = 'flint-richtext-table-size'
      const dimension = (name: string) => {
        const label = document.createElement('label')
        label.textContent = name
        const input = document.createElement('input')
        input.type = 'number'
        input.min = '1'
        input.step = '1'
        input.value = '3'
        input.required = true
        label.append(input)
        fields.append(label)
        return input
      }
      const rows = dimension(names.rows)
      const columns = dimension(names.columns)
      focusOnOpen = rows
      const submit = document.createElement('button')
      submit.type = 'button'
      submit.className = 'flint-button'
      submit.textContent = names.create
      actions.append(submit)
      size.addEventListener('input', () => { error.hidden = true })
      const insert = () => {
        if (!current.isEditable || !rows.reportValidity() || !columns.reportValidity()) return
        if (insertTable(current, rows.valueAsNumber, columns.valueAsNumber)) {
          dialog.close()
          current.view.focus()
        } else showLimit()
      }
      submit.addEventListener('click', insert)
      fields.addEventListener('keydown', event => {
        if (event.key !== 'Enter') return
        event.preventDefault()
        insert()
      })
      size.append(fields)
    }
    action(names.close, () => { dialog.close(); trigger.focus() })
    size.append(actions, error)
    dialog.replaceChildren(heading, size)
    dialog.showModal()
    focusOnOpen?.select()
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
