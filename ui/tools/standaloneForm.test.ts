import assert from 'node:assert/strict'
import { dirname, join, relative, resolve, sep } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import { formControls } from '../src/form/contract.ts'
import { pageBack } from '../src/shared/page.ts'
import { createStandaloneForm, formProps, type StandaloneForm } from '../src/shared/standaloneForm.ts'
import { sdkPackage } from './sdk.mjs'

const ui = fileURLToPath(new URL('..', import.meta.url))
const post: StandaloneForm = {
  title: 'Edit post', url: '/desk/posts/42', method: 'PATCH', submit: 'Save changes',
  back: { url: '/desk/posts', title: 'Posts', titles: { ru: 'Публикации' } },
  fields: [
    { key: 'title', kind: 'text', label: 'Title' },
    { key: 'body', kind: 'textarea', label: 'Body' },
    { key: 'category', kind: 'select', label: 'Category', choices: [{ value: 'local', label: 'Local' }] },
    { key: 'public', kind: 'checkbox', label: 'Public' },
  ],
  values: { revision: '9007199254740993', title: 'First' },
}

test('multiselect keeps IDs as strings and sends explicit clearing without changing untouched empty fields', async () => {
  const form: StandaloneForm = { ...post, fields: [
    { key: 'tags', kind: 'multiselect', label: 'Catalog' },
    { key: 'other', kind: 'multiselect', label: 'Other' },
  ], values: { tags: ['9007199254740993'], other: [] } }
  const writes: unknown[] = []
  const editor = createStandaloneForm(form, async (_url, options) => {
    writes.push(options.body)
    return { response: new Response(null, { status: 204 }) }
  })
  assert.deepEqual(formControls(form, 'edit')[0].selected, ['9007199254740993'])
  editor.change('tags', 'not-an-array')
  assert.equal(editor.getState().dirty, false)
  editor.change('tags', [])
  await editor.submit()
  assert.deepEqual(writes, [{ tags: [] }])
  assert.deepEqual(form.values.tags, ['9007199254740993'])
})

test('the form SDK entry only needs its own files and the selected renderer', () => {
  for (const client of ['react', 'vue']) {
    const { packageJSON, files } = sdkPackage(ui, client)
    const entry = packageJSON.exports['./form']
    assert.equal(entry.import, client === 'react' ? './form/react/Form.js' : './form/vue/index.js')
    assert.equal(entry.types, client === 'react' ? './form/react/Form.d.ts' : './form/vue/index.d.ts')
    assert.ok(files.has(client === 'react' ? 'form/react/Form.tsx' : 'form/vue/index.ts'))
    const root = join(ui, 'src/form')
    for (const [name, data] of files) {
      if (!name.startsWith('form/')) continue
      assert.ok(!name.startsWith(client === 'react' ? 'form/vue/' : 'form/react/'))
      for (const match of data.toString().matchAll(/(?:\bfrom\s+|^\s*import\s+|\bimport\(\s*|@import\s+)['"]([^'"]+)['"]/gm)) {
        const specifier = match[1]!
        if (!specifier.startsWith('.')) {
          assert.equal(specifier, client)
          continue
        }
        const target = relative(root, resolve(ui, 'src', dirname(name), specifier))
        assert.ok(!target.startsWith('..' + sep), name + ': ' + specifier)
      }
    }
  }
})

test('form controls receive unique label and error references and respect explicit checkbox values', () => {
  const fields = formControls({ ...post, errors: { body: 'Too long' }, disabled: true }, 'panel')
  assert.equal(fields[0]!.attrs['aria-invalid'], undefined)
  assert.equal(fields[1]!.attrs['aria-describedby'], fields[1]!.id + '-error')
  assert.equal(fields[1]!.attrs['aria-invalid'], true)
  assert.ok(fields.every(field => field.attrs.disabled))
  assert.equal(fields[2]!.blank, true)
  assert.equal(fields[3]!.checked, false)
  const other = formControls({ ...post, values: { public: true } }, 'second')
  assert.equal(other[3]!.checked, true)
  assert.notEqual(fields[0]!.id, other[0]!.id)
})

test('a retired option stays visible without adding it to the available choices', () => {
  const select = (category: string) => formControls({ ...post, values: { category } }, 'panel')[2]!
  assert.equal(select('local').unavailable, false)
  assert.equal(select('').unavailable, false)
  const retired = select('old')
  assert.equal(retired.unavailable, true)
  assert.equal(retired.value, 'old')
  assert.deepEqual(retired.options, [{ value: 'local', label: 'Local' }])
})

test('localizing the form leaves values, keys and choice data intact', () => {
  const values = { title: 'Title', category: 'local' }
  const props = formProps(post, { values, errors: { title: 'Required.' } }, text => 'Localized ' + text)
  assert.equal(props.fields[0].label, 'Localized Title')
  assert.equal(props.fields[0].key, 'title')
  assert.equal(props.errors?.title, 'Localized Required.')
  assert.equal(props.values, values)
  assert.equal(props.fields[2].choices, post.fields[2].choices)
})

test('POST and PATCH preserve the flat host request, validation draft and empty 204 confirmation', async () => {
  for (const method of ['POST', 'PATCH'] as const) {
    const submissions: unknown[] = []
    const editor = createStandaloneForm({ ...post, method }, async (url, options) => {
      submissions.push({ url, method: options.method, body: options.body })
      return submissions.length === 1
        ? { response: new Response(null, { status: 422 }), data: { errors: { body: ['Required.', 'Enter text.'] } } }
        : { response: new Response(null, { status: 204 }) }
    })
    editor.change('revision', '1')
    editor.change('title', 'Draft')
    await editor.submit()
    assert.deepEqual(submissions[0], {
      url: post.url, method,
      body: { revision: post.values.revision, title: 'Draft', body: '', public: false, category: '' },
    })
    assert.equal(editor.getState().values.title, 'Draft')
    assert.equal(editor.getState().errors.body, 'Required. Enter text.')
    assert.equal(editor.getState().dirty, true)
    editor.change('body', 'A local post')
    assert.equal(editor.getState().errors.body, undefined)
    await editor.submit()
    assert.equal(editor.getState().saved, true)
    assert.equal(editor.getState().dirty, false)
    await editor.submit()
    assert.equal(submissions.length, 2)
  }
})

test('the validation summary only repeats errors that have no visible field', async () => {
  for (const key of ['title', 'revision']) {
    const editor = createStandaloneForm(post, async () => ({
      response: new Response(null, { status: 422 }), data: { message: 'Required.', errors: { [key]: ['Required.'] } },
    }))
    await editor.submit()
    assert.equal(editor.getState().message, key === 'title' ? '' : 'Required.')
  }
})

test('hidden Laravel errors remain visible alongside the first invalid control', async () => {
  const editor = createStandaloneForm(post, async () => ({
    response: new Response(null, { status: 422 }),
    data: { message: 'Required.', errors: { title: ['Required.', 'Enter text.'], revision: ['Refresh the revision.'] } },
  }))
  await editor.submit()
  assert.deepEqual(editor.getState().errors, { title: 'Required. Enter text.' })
  assert.equal(editor.getState().message, 'Refresh the revision.')
})

test('conflicts and ambiguous writes retain the draft and prevent replay', async () => {
  for (const status of [409, 500, 0]) {
    let requests = 0
    const editor = createStandaloneForm(post, async () => {
      requests++
      if (!status) throw new Error('disconnected')
      return { response: new Response(null, { status }) }
    })
    editor.change('title', 'Draft')
    await editor.submit()
    await editor.submit()
    assert.equal(requests, 1)
    assert.equal(editor.getState().values.title, 'Draft')
    assert.equal(editor.getState().dirty, true)
    assert.equal(editor.getState().disabled, true)
    assert.equal(editor.getState().saved, false)
    assert.ok(editor.getState().message)
  }
})

test('form ignores duplicate submits and late replies after leaving a page', async () => {
  const delayed = Promise.withResolvers<void>()
  const signals: AbortSignal[] = []
  const editor = createStandaloneForm(post, async (_, { signal }) => {
    signals.push(signal!)
    await delayed.promise
    return { response: new Response(null, { status: 204 }) }
  })
  const leave = editor.subscribe(() => {})
  const first = editor.submit()
  await editor.submit()
  assert.equal(signals.length, 1)
  leave()
  assert.equal(signals[0]!.aborted, true)
  delayed.resolve()
  await first
  assert.equal(editor.getState().saved, false)
})

test('a failed return after saving only retries a read of the authorized parent', { timeout: 3000 }, async () => {
  assert.deepEqual(pageBack({}, post.back, 'ru'), { url: '/desk/posts', label: 'Публикации' })
  const breadcrumbs = [post.back!, { title: 'Edit post' }]
  assert.equal(pageBack({ breadcrumbs, slots: { breadcrumbs: [{ id: 'flint.breadcrumbs' }] } }, post.back, 'en'), undefined)
  assert.equal(pageBack({ breadcrumbs, slots: { breadcrumbs: [{ id: 'host.trail' }] } }, post.back, 'en')?.label, 'Posts')
  let writes = 0
  const editor = createStandaloneForm(post, async () => {
    writes++
    return { response: new Response(null, { status: 204 }) }
  })
  await editor.submit()
  for (const reason of ['veto', 'cancel', 'network', 'http', 'exception', 'ok']) {
    let destination: unknown
    await editor.leave({ visit(url, options) {
      destination = url
      assert.equal(options?.replace, true)
      assert.equal(options?.method ?? 'get', 'get')
      if (reason === 'veto') return
      if (reason === 'exception') throw new Error('interrupted')
      options?.onStart?.({} as never)
      if (reason === 'cancel') options?.onCancel?.()
      if (reason === 'network') options?.onNetworkError?.(new Error() as never)
      if (reason === 'http') options?.onHttpException?.({} as never)
      if (reason === 'ok') {
        options?.onBeforeUpdate?.({} as never)
        options?.onSuccess?.({} as never)
      }
      options?.onFinish?.({} as never)
    } }, 'ru')
    assert.equal(destination, post.back!.url)
    assert.equal(editor.getState().retryReturn, reason !== 'ok')
    assert.equal(editor.getState().disabled, true)
    await editor.submit()
  }
  assert.equal(writes, 1)
})

test('native inputs preserve local strings and connect both hints and errors', () => {
  const fields = formControls({
    fields: [
      { key: 'raw', label: 'Amount', kind: 'text', inputType: 'number', hint: 'Before tax' },
      { key: 'day', label: 'Day', kind: 'text', inputType: 'date' },
      { key: 'starts', label: 'Time', kind: 'text', inputType: 'time' },
      { key: 'contact', label: 'Contact', kind: 'text', inputType: 'email', readOnly: true },
      { key: 'status', label: 'Status', kind: 'select', readOnly: true },
      { key: 'private', label: 'Private', kind: 'checkbox', readOnly: true },
      { key: 'bad', label: 'Bad', kind: 'text', inputType: 'file' as 'email' },
    ],
    values: { raw: '12.50', day: '2026-11-30', starts: '08:03:59', private: true },
    errors: { raw: 'Too much.' },
  }, 'editor')
  assert.deepEqual(fields.slice(0, 4).map(field => field.inputType), ['number', 'date', 'time', 'email'])
  assert.deepEqual(fields.slice(0, 3).map(field => field.value), ['12.50', '2026-11-30', '08:03:59'])
  assert.equal(fields[0].step, 'any')
  assert.equal(fields[2].step, 1)
  assert.equal(fields[0].attrs['aria-describedby'], 'editor-field-0-hint editor-field-0-error')
  assert.equal(fields[3].attrs.disabled, undefined)
  assert.equal(fields[3].readOnly, true)
  assert.ok(fields[4].attrs.disabled && fields[5].attrs.disabled && fields[5].checked)
  assert.equal(fields[6].inputType, 'text')
})

test('read-only fields do not dirty the form or drop the original value on submit', async () => {
  const form = {
    ...post,
    fields: [{ key: 'title', label: 'Title', kind: 'text' as const, readOnly: true, hint: 'Managed by the author.' }],
  }
  const editor = createStandaloneForm(form, async (_, options) => {
    assert.deepEqual(options.body, post.values)
    return { response: new Response(null, { status: 204 }) }
  })
  editor.change('title', 'Replaced')
  assert.equal(editor.getState().dirty, false)
  assert.equal(formProps(form, editor.getState(), x => 'Help: ' + x).fields[0].hint, 'Help: Managed by the author.')
  await editor.submit()
  assert.equal(editor.getState().saved, true)
})

test('a read-only field cannot take focus away from the first editable error', async () => {
  const editor = createStandaloneForm({
    ...post, fields: post.fields.map(field => ({ ...field, readOnly: field.key === 'category' })),
  }, async () => ({
    response: new Response(null, { status: 422 }),
    data: { errors: { category: ['Category closed.'], title: ['Title is required.'] } },
  }))
  await editor.submit()
  assert.equal(editor.getState().message, 'Category closed.')
  assert.deepEqual(editor.getState().errors, { title: 'Title is required.' })
})
