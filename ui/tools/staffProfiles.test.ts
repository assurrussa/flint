import assert from 'node:assert/strict'
import test from 'node:test'

import { createStaffProfileEditor, requestStaffClose, type StaffRequestFn } from '../src/shared/staffProfiles.ts'

test('closing a staff drawer guards unsaved edits and ignores outdated confirmations', async () => {
  const editor = createStaffProfileEditor('/staff', {
    request: async <T>() => ({
      response: { status: 200, ok: true },
      data: {
        record: { id: '1', name: 'A', version: '1', values: { extension: '105' } },
        readable: ['extension'], editable: ['extension'], saveUrl: '/staff/1',
      } as T,
    }),
  })
  await editor.openProfile('1')
  editor.setField('extension', '110')
  await requestStaffClose(editor, async () => false)
  assert.equal(editor.getState().draft.extension, '110')
  await requestStaffClose(editor, async () => {
    editor.setField('extension', '120')
    return true
  })
  assert.equal(editor.getState().draft.extension, '120')
  await requestStaffClose(editor, async () => true)
  assert.equal(editor.getState().open, false)
  editor.dispose()
})

test('staff profile editor handles load, CAS save, 422 validation, 409 conflict, and 403 revocation', async () => {
  let mode: 'ok' | '422' | '409' | '403' = '422'
  let savedCalls = 0
  let accessChanged = 0

  const request: StaffRequestFn = async (url, opts) => {
    if (opts?.method === 'GET') {
      return {
        response: { status: 200, ok: true },
        data: {
          record: { id: 'emp-a', version: '1', name: 'Alice', subtitle: 'Engineering', values: { job_title: 'Engineer', extension: '101' } },
          readable: ['job_title', 'extension'],
          editable: ['job_title', 'extension'],
          saveUrl: '/admin/staff/emp-a',
        },
      }
    }
    if (mode === '422') {
      return { response: { status: 422, ok: false }, data: { errors: { extension: 'Too long' }, message: 'Check the submitted fields.' } }
    }
    if (mode === '409') {
      return {
        response: { status: 409, ok: false },
        data: {
          code: 'record_changed',
          current: { id: 'emp-a', version: '2', name: 'Alice', values: { job_title: 'Staff Engineer', extension: '101' } },
        },
      }
    }
    if (mode === '403') {
      return { response: { status: 403, ok: false }, data: { message: 'Access denied.' } }
    }
    return {
      response: { status: 200, ok: true },
      data: {
        changed: true,
        record: { id: 'emp-a', version: '3', name: 'Alice', values: { job_title: 'Principal', extension: '101' } },
        readable: ['job_title', 'extension'],
        editable: ['job_title', 'extension'],
        saveUrl: '/admin/staff/emp-a',
      },
    }
  }

  const editor = createStaffProfileEditor('/admin/staff', {
    request,
    notifyOnOutcome: false,
    onSaved: () => { savedCalls++ },
    onAccessChanged: () => { accessChanged++ },
  })

  assert.equal(await editor.openProfile('emp-a'), true)
  assert.equal(editor.getState().record?.version, '1')
  assert.equal(editor.getState().hasChanges, false)

  // 422 validation
  editor.setField('extension', '999999999999')
  assert.equal(editor.getState().hasChanges, true)
  assert.equal(await editor.save(), false)
  assert.equal(editor.getState().write.errors.extension, 'Too long')

  // 409 conflict + keep draft adopts version 2
  editor.setField('extension', '101')
  editor.setField('job_title', 'Principal')
  mode = '409'
  assert.equal(await editor.save(), false)
  assert.equal(editor.getState().write.conflict?.version, '2')
  editor.resolveConflict(true)
  assert.equal(editor.getState().record?.version, '2')
  assert.equal(editor.getState().draft.job_title, 'Principal')

  // Valid CAS save
  mode = 'ok'
  assert.equal(await editor.save(), true)
  assert.equal(savedCalls, 1)
  assert.equal(editor.getState().record?.version, '3')
  assert.equal(editor.getState().hasChanges, false)

  // Revocation (403) closes drawer and refreshes directory
  editor.setField('job_title', 'Director')
  mode = '403'
  assert.equal(await editor.save(), false)
  assert.equal(editor.getState().open, false)
  assert.equal(accessChanged, 1)
  editor.dispose()
})
