import assert from 'node:assert/strict'
import test from 'node:test'
import type { FormProps, ListProps } from '../src/shared/contracts.ts'
import { createEditor, editorHasChanges, formPayload } from '../src/shared/editor.ts'
import { relationRows, type RelationTab } from '../src/shared/relations.ts'

test('tracks pivot edits in editor state and includes pivotValues in formPayload', () => {
  const props: FormProps = {
    mode: 'edit',
    submitUrl: '/admin/projects/1',
    resource: {
      key: 'projects',
      title: 'Projects',
      url: '/admin/projects',
      canCreate: true,
      fields: [
        {
          key: 'members',
          label: 'Members',
          kind: 'multiselect',
          relationMany: true,
          read: true,
          create: true,
          update: true,
          nullable: false,
          required: false,
          filter: false,
          pivotFields: [
            {
              key: 'role',
              label: 'Role',
              kind: 'select',
              read: true,
              create: true,
              update: true,
              nullable: false,
              required: true,
              filter: false,
            },
          ],
        },
      ],
    },
    record: {
      id: '1',
      snapshot: 'abc',
      values: { members: ['10'] },
      pivotValues: { members: { '10': { role: 'lead' } } },
    },
  }

  const editor = createEditor(props, () => {})
  assert.equal(editorHasChanges('edit', editor.getState()), false)

  editor.setPivot('members', '10', 'role', 'editor')
  assert.equal(editorHasChanges('edit', editor.getState()), true)
  assert.deepEqual(editor.getState().changedPivot, {
    members: { '10': { role: 'editor' } },
  })

  const payload = formPayload({}, undefined, undefined, undefined, undefined, undefined, editor.getState().changedPivot)
  assert.deepEqual(payload, {
    values: {},
    revision: undefined,
    pivotValues: { members: { '10': { role: 'editor' } } },
  })

  // Reverting to initial pivot value clears dirty state.
  editor.setPivot('members', '10', 'role', 'lead')
  assert.equal(editorHasChanges('edit', editor.getState()), false)
})

test('appends pivot columns and Edit pivot action on relation tables', () => {
  const tab: RelationTab = {
    key: 'members',
    title: 'Members',
    url: '/admin/projects/1/relations/members',
    pivotFields: [
      {
        key: 'role',
        label: 'Role',
        kind: 'select',
        read: true,
        create: true,
        update: true,
        nullable: false,
        required: true,
        filter: false,
      },
    ],
    pivotChoices: {
      role: [{ value: 'lead', label: 'Project Lead' }],
    },
  }
  const page: ListProps = {
    resource: {
      key: 'members',
      title: 'Members',
      url: '/admin/members',
      canCreate: false,
      fields: [
        {
          key: 'name',
          label: 'Name',
          kind: 'text',
          read: true,
          create: true,
          update: true,
          nullable: false,
          required: true,
          filter: false,
        },
      ],
    },
    rows: [
      {
        id: '10',
        values: { name: 'Alice' },
        pivot: { role: 'lead' },
        pivotUrl: '/admin/projects/1/relations/members/records/10/pivot',
      },
    ],
    page: 1,
    pageSize: 10,
    total: 1,
  }

  const view = relationRows(page, 'en', true, tab, false)
  assert.deepEqual(view.columns.map(c => c.key), ['name', '__pivot:role'])
  assert.equal(view.rows[0]?.values['__pivot:role'], 'Project Lead')
  assert.deepEqual(view.rows[0]?.actions.map(a => a.key), ['pivot'])

  // Picker hides pivot columns and row actions.
  const pickerView = relationRows(page, 'en', false, tab, true)
  assert.deepEqual(pickerView.columns.map(c => c.key), ['name'])
  assert.deepEqual(pickerView.rows[0]?.actions, [])
})
