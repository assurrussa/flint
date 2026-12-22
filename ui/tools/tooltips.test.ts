import assert from 'node:assert/strict'
import test from 'node:test'

import { cellTooltip } from '../src/datagrid/tooltips.ts'
import { formControls } from '../src/form/contract.ts'
import { localizedHeaderLinks, sidebarLink } from '../src/shared/navigation.ts'
import { rowControlGroups } from '../src/shared/standaloneGrid.ts'

test('cell help prefers the visible record annotation and never reads inherited names', () => {
  const column = { key: 'title', label: 'Title', tooltip: 'Column help' }
  const row = { id: '42', values: { title: 'Draft' } }
  assert.equal(cellTooltip(row, column), 'Column help')
  assert.equal(cellTooltip({ ...row, fieldTooltips: { title: '<em>New</em>' } }, column), '<em>New</em>')
  assert.equal(cellTooltip({ ...row, fieldTooltips: {} }, { key: 'constructor', label: 'Type' }), undefined)
})

test('standalone form help preserves error and hint references', () => {
  const [control] = formControls({
    fields: [{ key: 'name', label: 'Name', kind: 'text', tooltip: 'Public name', hint: 'Shown to readers' }],
    values: {}, errors: { name: 'Required' },
  }, 'profile')
  assert.equal(control!.attrs['aria-describedby'], 'profile-field-0-tip profile-field-0-hint profile-field-0-error')
})

test('authorized links, badges and row actions expose explicit help separately from labels', () => {
  const link = { id: 'files', title: 'Files', url: '/desk/files', tooltip: 'Private files' }
  assert.equal(sidebarLink(link, 'en', {}).help, 'Private files')
  assert.equal(sidebarLink(link, 'en', { files: { count: 2, tooltip: 'Awaiting review' } }).help, 'Awaiting review')
  const links = localizedHeaderLinks([{ ...link, label: 'Files' }], 'en')
  assert.equal(links[0]!.tooltip, 'Private files')
  const groups = rowControlGroups({ id: '1', values: {}, actions: [
    { key: 'edit', url: '/desk/files/1', label: 'Edit', tooltip: 'Rename this file' },
  ] }, text => text)
  assert.equal(groups[0]!.controls[0]!.attrs['data-flint-tooltip'], 'Rename this file')
  assert.equal(groups[0]!.controls[0]!.attrs.title, undefined)
})
