import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'
import { fileURLToPath } from 'node:url'

import type { ListProps, ListRecord } from '../src/shared/contracts.ts'
import { ensureLocale } from '../src/shared/locale.ts'
import { listFilters, listResult, rowActionGroups, selectableRows, trashMode } from '../src/shared/list.ts'
import { computeFloatingPosition } from '../src/shared/popoverPosition.ts'
import { actionChoiceSource, newActionDraft, recordActionControls } from '../src/shared/recordActions.ts'
import { searchOptions } from '../src/shared/recordNavigation.ts'
import { filterSearchCommands, registerSearchCommands } from '../src/shared/searchCommands.ts'

const root = fileURLToPath(new URL('..', import.meta.url))
await ensureLocale('ru')

test('computeFloatingPosition flips block and inline near viewport edges and clamps', () => {
  const normal = computeFloatingPosition(
    { top: 40, left: 20, right: 120, bottom: 72, width: 100, height: 32 },
    { width: 180, height: 120 },
    { width: 800, height: 600 },
    'start',
  )
  assert.equal(normal.top, 78)
  assert.equal(normal.left, 20)
  assert.equal(normal.flippedBlock, false)
  assert.equal(normal.flippedInline, false)

  const bottomRight = computeFloatingPosition(
    { top: 520, left: 680, right: 780, bottom: 552, width: 100, height: 32 },
    { width: 200, height: 160 },
    { width: 800, height: 600 },
    'start',
  )
  assert.equal(bottomRight.flippedBlock, true)
  assert.equal(bottomRight.flippedInline, true)
  assert.equal(bottomRight.top, 520 - 6 - 160)
  assert.equal(bottomRight.left, 780 - 200)
})

test('registerSearchCommands integrates into Cmd+K searchOptions and cleans up', () => {
  let ran = 0
  const unregister = registerSearchCommands([
    {
      id: 'export-ledger',
      title: 'Export ledger',
      titles: { ru: 'Выгрузить реестр' },
      group: 'Finance',
      keywords: ['csv', 'report'],
      onSelect: () => { ran++ },
    },
  ])
  try {
    assert.equal(filterSearchCommands('en', 'csv').length, 1)
    assert.equal(filterSearchCommands('ru', 'реестр').length, 1)
    const opts = searchOptions({ searchItems: [{ title: 'Orders', url: '/admin/orders' }] }, 'en', 'ledger', [])
    assert.equal(opts.length, 1)
    assert.equal(opts[0]!.heading, 'Finance')
    opts[0]!.onSelect?.()
    assert.equal(ran, 1)
  } finally {
    unregister()
  }
  assert.equal(filterSearchCommands('en', 'csv').length, 0)
})

test('3-mode soft delete normalizes legacy deleted=true and supports forceDelete actions', () => {
  assert.equal(trashMode(undefined), '')
  assert.equal(trashMode('without'), '')
  assert.equal(trashMode('false'), '')
  assert.equal(trashMode('with'), 'with')
  assert.equal(trashMode('only'), 'only')
  assert.equal(trashMode('true'), 'only')

  const row: ListRecord = {
    id: '9',
    revision: '2',
    values: { title: 'Old' },
    trashed: true,
    restoreUrl: '/admin/posts/9/restore',
    forceDeleteUrl: '/admin/posts/9/force',
  }
  const base: ListProps = {
    resource: {
      key: 'posts',
      title: 'Posts',
      url: '/admin/posts',
      canCreate: true,
      softDelete: true,
      fields: [],
      filters: [{
        key: 'deleted',
        label: 'Deleted',
        kind: 'select',
        choices: [
          { value: 'with', label: 'With deleted' },
          { value: 'only', label: 'Deleted only' },
        ],
      }],
    },
    bulkForceDeleteUrl: '/admin/posts/bulk-force-delete',
    rows: [row],
    page: 1,
    pageSize: 20,
    total: 1,
  }

  const only = listResult({ ...base, rows: [], filters: { deleted: 'true' } }, 'en', false, false)
  assert.equal(only.empty.label, 'Trash is empty.')
  assert.deepEqual(only.activeFilters, [{ key: 'deleted', label: 'Deleted only', value: '' }])
  assert.equal(listFilters({ ...base, filters: { deleted: 'true' } }, 'en')[0]!.choices?.length, 2)

  const withDeleted = listResult({ ...base, rows: [], filters: { deleted: 'with' } }, 'en', false, false)
  assert.equal(withDeleted.empty.label, 'No records available yet.')
  assert.deepEqual(withDeleted.activeFilters, [{ key: 'deleted', label: 'With deleted', value: '' }])

  assert.equal(selectableRows(base).length, 1)
  const groups = rowActionGroups(base.resource, row, true)
  const flatActions = groups.flatMap(g => g.actions)
  assert.ok(flatActions.includes('restore'))
  assert.ok(flatActions.includes('forceDelete'))
})

test('actionChoiceSource builds field-scoped choices URL for dynamic action selects', () => {
  const row: ListRecord = {
    id: '1',
    revision: '1',
    values: {},
    recordActions: [{ key: 'send', url: '/office/orders/1/actions/send' }],
  }
  const [control] = recordActionControls([
    {
      key: 'send',
      label: 'Send',
      sideEffectOnly: true,
      form: {
        fields: [{ key: 'channel', label: 'Channel', kind: 'select', read: true, create: true, update: false, nullable: false, required: true, filter: false }],
        choiceSearch: ['channel'],
        choicesUrl: '/office/orders/actions/send/choices',
      },
    },
  ], row, 'en')
  assert.ok(control)
  const draft = newActionDraft(control)
  assert.equal(actionChoiceSource(draft, 'channel'), '/office/orders/actions/send/choices?field=channel')
  assert.equal(actionChoiceSource(draft, 'other'), undefined)
})

test('React and Vue SDKs expose symmetrical Phase 4 layout, rich field, and command exports', () => {
  const required = [
    'Columns', 'Stack', 'DescriptionList', 'FieldRenderer', 'MarkdownEditor', 'CodeEditor',
    'ColorField', 'TagsField', 'KeyValueField', 'JSONRepeaterField', 'registerSearchCommands',
    'ColumnsProps', 'StackProps', 'DescriptionListProps', 'FieldRendererProps',
    'NotificationAction', 'SearchCommand', 'ActionEffect', 'ActionDownload',
  ]
  for (const client of ['react', 'vue'] as const) {
    const path = `${root}/src/${client}/index.${client === 'react' ? 'tsx' : 'ts'}`
    const source = ts.createSourceFile(path, readFileSync(path, 'utf8'), ts.ScriptTarget.Latest)
    const names = new Set(source.statements.flatMap(statement =>
      ts.isExportDeclaration(statement) && statement.exportClause && ts.isNamedExports(statement.exportClause)
        ? statement.exportClause.elements.map(element => element.name.text)
        : [],
    ))
    for (const name of required) {
      assert.ok(names.has(name), `${client} SDK missing export ${name}`)
    }
  }
})
