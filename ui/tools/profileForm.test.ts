import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'

import type { ProfileField, ProfileFormDescriptor, ProfileSection } from '../src/shared/contracts.ts'
import {
  createProfileForm,
  diffProfileValues,
  formatProfileValue,
  groupProfileFields,
} from '../src/shared/profileForm.ts'

const fields: ProfileField[] = [
  { key: 'job_title', kind: 'text', label: 'Job title', required: true },
  {
    key: 'work_mode',
    kind: 'select',
    label: 'Work mode',
    options: [
      { value: 'remote', label: 'Remote', labels: { ru: 'Удалённо' } },
      { value: 'hybrid', label: 'Hybrid', labels: { ru: 'Гибрид' } },
    ],
  },
  { key: 'on_call', kind: 'boolean', label: 'On call' },
  { key: 'start_date', kind: 'date', label: 'Start date' },
  { key: 'notes', kind: 'textarea', label: 'Notes' },
]

await ensureLocale('ru')

test('diffProfileValues distinguishes omit, explicit null for date, false for boolean, and empty string', () => {
  const fieldMap = new Map(fields.map(f => [f.key, f]))
  const baseline = {
    job_title: 'Engineer',
    work_mode: 'remote',
    on_call: true,
    start_date: '2026-01-15',
    notes: 'Platform',
  }
  const draft = {
    job_title: 'Engineer', // unchanged -> omitted!
    work_mode: 'hybrid',
    on_call: false,        // boolean false preserved
    start_date: '',        // optional date cleared -> explicit null!
    notes: '',             // textarea cleared -> explicit ""
  }
  const patch = diffProfileValues(baseline, draft, fields.map(f => f.key), fieldMap)
  assert.equal('job_title' in patch, false)
  assert.equal(patch.work_mode, 'hybrid')
  assert.equal(patch.on_call, false)
  assert.equal(patch.start_date, null)
  assert.equal(patch.notes, '')
})

test('formatProfileValue and groupProfileFields render localized labels and filter sections', () => {
  assert.equal(formatProfileValue(fields[1]!, 'remote', 'ru'), 'Удалённо')
  assert.equal(formatProfileValue(fields[2]!, true, 'en'), 'Yes')
  assert.equal(formatProfileValue(fields[2]!, false, 'ru'), 'Нет')
  assert.equal(formatProfileValue(fields[3]!, '', 'en'), '—')

  const sections: ProfileSection[] = [
    { key: 'role', title: 'Role', fields: [fields[0]!, fields[1]!] },
    { key: 'sched', title: 'Schedule', fields: [fields[2]!, fields[3]!] },
  ]
  const visible = groupProfileFields(fields, sections, new Set(['work_mode']))
  assert.equal(visible.length, 1)
  assert.equal(visible[0]!.key, 'role')
  assert.equal(visible[0]!.fields.length, 1)
  assert.equal(visible[0]!.fields[0]!.key, 'work_mode')
})

test('createProfileForm sends sparse typed PATCH and handles 422 and 200', async () => {
  let submitted: unknown
  let failOnce = true
  const initial: ProfileFormDescriptor = {
    url: '/admin/settings/profile',
    patchUrl: '/admin/settings/profile',
    fields: [
      { ...fields[0]!, value: 'Engineer' },
      { ...fields[2]!, value: true },
      { ...fields[3]!, value: '2026-01-15' },
    ],
  }
  const form = createProfileForm(initial, {
    notifyOnOutcome: false,
    request: async (_url, opts) => {
      submitted = opts?.body
      if (failOnce) {
        failOnce = false
        return {
          response: { status: 422, ok: false },
          data: { errors: { job_title: 'Required' }, message: 'Check fields.' },
        }
      }
      return {
        response: { status: 200, ok: true },
        data: {
          changed: true,
          form: {
            ...initial,
            fields: [
              { ...fields[0]!, value: 'Engineer' },
              { ...fields[2]!, value: false },
              { ...fields[3]!, value: '' },
            ],
          },
        },
      }
    },
  })

  form.setField('on_call', false)
  form.setField('start_date', '')
  assert.equal(form.getState().hasChanges, true)
  assert.equal(await form.submit(), false)
  assert.equal(form.getState().write.errors.job_title, 'Required')

  assert.equal(await form.submit(), true)
  assert.deepEqual(submitted, { values: { on_call: false, start_date: null } })
  assert.equal(form.getState().hasChanges, false)
  form.dispose()
})
