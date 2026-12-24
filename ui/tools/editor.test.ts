import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'

import type { Router } from '@inertiajs/core'
import type { FormProps } from '../src/shared/contracts.ts'
import { createEditor, editorMessage, formBreadcrumbs, formFields } from '../src/shared/editor.ts'

const resource: FormProps['resource'] = {
  key: 'categories', title: 'Categories', url: '/admin/categories', fields: [], canCreate: true,
}

await ensureLocale('ru')

test('only a mounted draft guards reload and Inertia navigation, including files and restored uploads', t => {
  const tab = new EventTarget()
  for (const [name, value] of [['window', tab], ['document', new EventTarget()]] as const) {
    const original = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, name, original)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  let listeners = 0
  const router = {
    on(name: string) {
      assert.equal(name, 'before')
      listeners++
      return () => { listeners-- }
    },
    visit() {},
  }
  function expectGuard(active: boolean) {
    assert.equal(listeners, Number(active))
    assert.equal(tab.dispatchEvent(new Event('beforeunload', { cancelable: true })), !active)
  }

  const create = createEditor({ resource, mode: 'create', submitUrl: resource.url, initialValues: { name: 'Suggested' } }, () => {}, router)
  const unmount = create.subscribe(() => {})
  expectGuard(false)
  create.set('name', 'Changed')
  expectGuard(true)
  create.set('name', 'Suggested')
  expectGuard(false)
  create.setFile('photo', new File(['image'], 'photo.png'))
  expectGuard(true)
  create.setFile('photo')
  expectGuard(false)
  create.set('name', 'One')
  create.set('name', 'Two')
  expectGuard(true)
  unmount()
  expectGuard(false)

  const pending = { receipt: 'receipt', name: 'clip.mp4', expiresAt: new Date(Date.now() + 60000).toISOString() }
  const edit = createEditor({
    resource, mode: 'edit', submitUrl: resource.url + '/1',
    record: { id: '1', revision: '2', values: { name: 'Saved' } },
    tusUploads: { video: { endpoint: '/tus', statusUrl: '/status', chunkSize: 100, pending } },
  }, () => {}, router)
  const close = edit.subscribe(() => {})
  expectGuard(false)
  edit.adoptPendingUpload('video')
  expectGuard(true)
  close()
  expectGuard(false)
})

function mockRequest(t: Parameters<Parameters<typeof test>[1]>[0], replies: Array<{ status: number, body: object }>, urls?: string[]) {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, 'document')
  Object.defineProperty(globalThis, 'document', { configurable: true, value: { querySelector: () => null } })
  t.after(() => {
    if (descriptor) Object.defineProperty(globalThis, 'document', descriptor)
    else Reflect.deleteProperty(globalThis, 'document')
  })
  const requests: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    urls?.push(url)
    requests.push(init.body instanceof FormData ? init.body : JSON.parse(String(init.body)))
    const reply = replies.shift()
    assert.ok(reply)
    return Response.json(reply.body, { status: reply.status })
  })
  return requests
}

test('undo on a new HTML field preserves omitted, null and empty initial values', async t => {
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }], [])
  const fields = ['absent', 'nullable', 'empty'].map(key => ({
    key, label: key, kind: 'html', read: true, create: true, update: true, nullable: key === 'nullable',
  }))
  const initialValues = { nullable: null, empty: '' }
  const editor = createEditor({
    mode: 'create', resource: { ...resource, fields }, submitUrl: resource.url, initialValues,
  }, () => {})
  for (const { key } of fields) editor.set(key, '<p>x</p>')
  editor.set('absent', null)
  editor.set('nullable', null)
  editor.set('empty', '')
  assert.deepEqual(editor.getState().changed, {})
  await editor.submit('save')
  assert.deepEqual(requests, [{ values: initialValues }])
})

test('create suggestions and explicit overrides survive a failed save', async t => {
  const backUrl = resource.url + '?filter.active=true&page=2'
  const urls: string[] = []
  const requests = mockRequest(t, [
    { status: 422, body: { errors: { name: 'Required' } } },
    { status: 200, body: { location: backUrl } },
  ], urls)
  const fields = ['enabled', 'hidden'].map(key => ({
    key, label: key, kind: 'boolean', read: true, create: true, update: true, nullable: false, required: false, filter: false,
  }))
  const initialValues = { enabled: true, price: '7', sizes: ['M'], name: 'Suggested' }
  const editor = createEditor({
    mode: 'create', resource: { ...resource, fields }, submitUrl: resource.url, backUrl, initialValues,
    record: { id: '', values: { post: '81' } },
  }, () => {})
  const initial = { ...initialValues, hidden: false, post: '81' }
  assert.deepEqual(editor.getState().values, initial)
  assert.deepEqual(editor.getState().changed, {})
  editor.set('name', '')
  editor.set('enabled', false)
  editor.set('price', '0')
  editor.set('sizes', [])
  const cleared = { ...initial, enabled: false, price: '0', sizes: [], name: '' }
  await editor.submit('save')
  assert.deepEqual(editor.getState().values, cleared)
  editor.set('name', 'Saved')
  await editor.submit('save')
  assert.deepEqual(requests, [{ values: cleared }, { values: { ...cleared, name: 'Saved' } }])
  assert.deepEqual(urls, [backUrl, backUrl])
})

test('the form return link and deletion use list context independently of custom links and upload targets', async t => {
  const query = '?filter.name=Office+supplies&sort=-name&page=4'
  const backUrl = resource.url + query
  const target = resource.url + '/1'
  const urls: string[] = []
  const requests = mockRequest(t, [{ status: 200, body: { location: backUrl } }], urls)
  const visits: string[] = []
  const props: FormProps = {
    resource, mode: 'edit', submitUrl: target, deleteUrl: target, backUrl,
    initialValues: { enabled: true }, record: { id: '1', revision: '2', values: { name: 'Existing' } },
  }
  const editor = createEditor(props, url => visits.push(url))
  assert.deepEqual(editor.getState().values, { name: 'Existing' })
  const click = { button: 0, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, preventDefault() {} }
  editor.leave(click)
  editor.leave(click, '/custom')
  editor.leave({ ...click, metaKey: true })
  await editor.submit('delete')
  assert.deepEqual(visits, [backUrl, '/custom', backUrl])
  assert.deepEqual(urls, [target + query])
  assert.deepEqual(requests, [{ values: {}, revision: '2' }])
  assert.equal(props.submitUrl, target)
})

test('a form changes only its existing resource breadcrumb and keeps the original navigation intact', () => {
  const backUrl = resource.url + '?filter.active=true&page=2'
  const home = { title: 'Home', url: '/admin' }
  const list = { title: resource.title, url: resource.url }
  const current = { title: 'New record' }
  const props: FormProps = { resource, mode: 'create', backUrl, breadcrumbs: [home, list, current] }
  const onSuccess = () => {}
  assert.deepEqual(formBreadcrumbs(props, onSuccess), [home, { ...list, url: backUrl, onSuccess }, current])
  assert.equal(list.url, resource.url)
  assert.deepEqual(formBreadcrumbs({ ...props, breadcrumbs: [home, current] }, onSuccess), [home, current])
})

test('returning from a form corrects an empty page once and only on the expected list', async t => {
  const backUrl = resource.url + '?filter.active=true&page=2'
  const refresh = resource.url + '?filter.active=true'
  const urls: string[] = []
  mockRequest(t, [{ status: 200, body: { location: backUrl } }], urls)
  const visits: unknown[] = []
  let result = { resource, gridPager: { refresh } }
  const visit: Router['visit'] = (url, options) => {
    visits.push([url, options?.replace])
    options?.onSuccess?.({
      component: 'Flint/Resources/Index', props: result,
      flash: { flintForm: { formId: options.headers?.['X-Flint-Form-Id'], success: true } },
    } as never)
    options?.onFinish?.({} as never)
  }
  const router = { visit, on: () => () => {} }
  const props: FormProps = {
    resource, mode: 'edit', backUrl, deleteUrl: resource.url + '/1',
    record: { id: '1', revision: '2', values: {} },
  }
  const editor = createEditor(props, () => assert.fail('unexpected navigation'), router)
  const click = { button: 0, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, preventDefault() {} }
  editor.leave(click)
  assert.deepEqual(visits.splice(0), [[backUrl, undefined], [refresh, true]])
  await editor.submit('delete')
  assert.deepEqual(urls, [resource.url + '/1?filter.active=true&page=2'])
  assert.deepEqual(visits.splice(0), [[backUrl, undefined], [refresh, true]])

  await createEditor({ ...props, nativeForms: true }, () => {}, router).submit('delete')
  assert.deepEqual(visits.splice(0), [[urls[0], undefined], [refresh, true]])
  result = { ...result, resource: { ...resource, url: '/admin/other' } }
  editor.leave(click)
  assert.deepEqual(visits, [[backUrl, undefined]])
})

test('clean and reverted edits do not submit an update', async t => {
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const editor = createEditor({
    resource, mode: 'edit', submitUrl: resource.url + '/1',
    record: { id: '1', revision: '1', values: { name: 'Initial' } },
  }, () => {})

  await editor.submit('save')
  editor.set('name', 'Draft')
  editor.set('name', 'Initial')
  await editor.submit('save')
  assert.deepEqual(requests, [])
  assert.equal(editor.getState().busy, false)

  editor.set('name', 'Saved')
  await editor.submit('save')
  assert.deepEqual(requests, [{ values: { name: 'Saved' }, revision: '1' }])
})

test('retry submits only changed fields with the new revision and latches success', async t => {
  const latest = { id: '1', revision: '2', values: { name: 'Initial', description: 'Another edit' } }
  const requests = mockRequest(t, [
    { status: 409, body: { record: latest } },
    { status: 200, body: { location: resource.url } },
  ])
  const visits: string[] = []
  const editor = createEditor({
    resource, mode: 'edit', submitUrl: resource.url + '/1',
    record: { ...latest, revision: '1', values: { name: 'Initial', description: 'Original' } },
  }, url => visits.push(url))

  editor.set('name', 'My edit')
  editor.set('description', 'Original')
  await editor.submit('save')
  assert.equal(editor.getState().conflict?.record.revision, '2')
  assert.equal(editor.getState().values.name, 'My edit')
  await editor.submit('save')
  await editor.submit('save', true)
  assert.deepEqual(requests, [
    { values: { name: 'My edit' }, revision: '1' },
    { values: { name: 'My edit' }, revision: '2' },
  ])
  assert.deepEqual(visits, [resource.url])
  assert.equal(editor.getState().busy, true)
  await editor.submit('save', true)
  assert.equal(requests.length, 2)
})

test('confirmed creation cannot be repeated while navigation is pending', async t => {
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const editor = createEditor({ resource, mode: 'create', submitUrl: resource.url }, () => {})
  editor.set('name', 'First record')
  await editor.submit('save')
  await editor.submit('save')
  assert.equal(requests.length, 1)
})

test('a dialog waits for the write result before allowing dismissal', async t => {
  mockRequest(t, [{ status: 500, body: {} }])
  const visits: string[] = []
  const editor = createEditor({ resource, mode: 'create', submitUrl: resource.url }, url => visits.push(url))
  const saving = editor.submit('save')
  editor.dismiss()
  assert.deepEqual(visits, [])
  await saving
  assert.equal(editor.getState().code, 'unconfirmed_mutation')
  editor.dismiss()
  assert.deepEqual(visits, [resource.url])
})

test('a factually successful write does not redirect an abandoned form', async t => {
  mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const location = { href: resource.url + '/create' }
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location } })
  t.after(() => { Reflect.deleteProperty(globalThis, 'window') })

  const visits: string[] = []
  const editor = createEditor({ resource, mode: 'create', submitUrl: resource.url }, url => visits.push(url))
  const unsubscribe = editor.subscribe(() => {})
  const pending = editor.submit('save')
  unsubscribe()
  location.href = '/admin/settings'
  await pending

  assert.deepEqual(visits, [])
})

test('a server error with unknown write outcome keeps the draft and prevents repeat creation', async t => {
  const requests = mockRequest(t, [{ status: 500, body: { message: 'Server error' } }])
  const editor = createEditor({ resource, mode: 'create', submitUrl: resource.url }, () => {})
  editor.set('name', 'First record')
  await editor.submit('save')
  assert.equal(editor.getState().values.name, 'First record')
  assert.match(editor.getState().message, /Check the record before retrying/)
  await editor.submit('save')
  assert.equal(requests.length, 1)
})

test('new page props and language changes cannot replace the revision of a dirty editor', async t => {
  const original = { id: '1', revision: '1', values: { name: 'Initial' } }
  const latest = { id: '1', revision: '2', values: { name: 'Changed elsewhere' } }
  const requests = mockRequest(t, [
    { status: 422, body: { errors: { name: 'This field is required.' }, errorCodes: { name: 'field_required' } } },
    { status: 409, body: { record: latest } },
  ])
  const props: FormProps = { resource, mode: 'edit', submitUrl: resource.url + '/1', record: original }
  const editor = createEditor(props, () => {})
  editor.set('name', '')
  await editor.submit('save')
  assert.equal(editor.getState().errorCodes.name, 'field_required')
  props.locale = 'ru'
  props.record = latest
  assert.equal(editor.getState().values.name, '')
  editor.set('name', 'My change')
  await editor.submit('save')
  assert.deepEqual(requests, [
    { values: { name: '' }, revision: '1' },
    { values: { name: 'My change' }, revision: '1' },
  ])
  assert.equal(editor.getState().conflict?.record.revision, '2')
})

test('saved file removal is an explicit null, can be undone, and never accompanies a replacement', async t => {
  const field = {
    key: 'photo', label: 'Photo', kind: 'text', read: true, create: true, update: true,
    nullable: false, required: false, filter: false, sortable: false,
    upload: { mode: 'multipart', preview: 'image', mediaTypes: ['image/png'], maxBytes: 4096 } as const,
  }
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const original = '/admin/categories/1/files/photo'
  const uploadField = { ...field, upload: { ...field.upload, mediaTypes: [...field.upload.mediaTypes] } }
  const editor = createEditor({
    resource: { ...resource, fields: [uploadField] }, mode: 'edit', submitUrl: resource.url + '/1',
    record: { id: '1', revision: '1', values: { photo: original } },
  }, () => {})

  assert.equal(editor.fileRemovalState(uploadField), 'available')
  editor.toggleFileRemoval(uploadField)
  assert.equal(editor.fileRemovalState(uploadField), 'staged')
  editor.toggleFileRemoval(uploadField)
  assert.equal(editor.getState().values.photo, original)
  await editor.submit('save')
  assert.deepEqual(requests, [])

  editor.toggleFileRemoval(uploadField)
  editor.setFile('photo', new File(['replacement'], 'replacement.png'))
  assert.deepEqual(editor.getState().changed, {})
  assert.equal(editor.fileRemovalState(uploadField), undefined)
  editor.setFile('photo')
  editor.toggleFileRemoval(uploadField)
  await editor.submit('save')
  assert.deepEqual(requests, [{ values: { photo: null }, revision: '1' }])
})

test('multipart submits manual processing only for selected files with that profile', async t => {
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const fields: FormProps['resource']['fields'] = ['photo', 'cleared', 'automatic', 'plain'].map(key => ({
    key, label: key, kind: 'text', read: true, create: true, update: true,
    nullable: true, required: false, filter: false,
    upload: { mode: 'multipart', preview: 'image', mediaTypes: ['image/png'], maxBytes: 4096,
      processingMode: key === 'automatic' ? 'automatic' : key === 'plain' ? undefined : 'manual' },
  }))
  const editor = createEditor({ resource: { ...resource, fields }, mode: 'create', submitUrl: resource.url }, () => {})
  const file = new File(['image'], 'photo.png')
  editor.setFile('photo', file)
  editor.setFile('photo', file, true)
  editor.setFile('cleared', file, true)
  editor.setFile('cleared')
  editor.setFile('automatic', file, true)
  editor.setFile('plain', file, true)
  await editor.submit('save')

  const [body] = requests
  assert.ok(body instanceof FormData)
  assert.equal(body.get('processFiles'), '["photo"]')
  assert.ok(body.get('files[photo]') instanceof File)
  assert.ok(body.get('files[automatic]') instanceof File)
  assert.ok(body.get('files[plain]') instanceof File)
  assert.equal(body.get('files[cleared]'), null)
})

test('a recovered upload is attached only after explicit selection and versioned save', async t => {
  const requests = mockRequest(t, [{ status: 200, body: { location: resource.url } }])
  const field: FormProps['resource']['fields'][number] = {
    key: 'video', label: 'Video', kind: 'text', read: true, create: false, update: true,
    nullable: true, required: false, filter: false, sortable: false,
    upload: { mode: 'tus', mediaTypes: ['video/mp4'], maxBytes: 4096, preview: 'video' },
  }
  const pending = { receipt: 'receipt-123', name: 'replacement.mp4', expiresAt: new Date(Date.now() + 86400000).toISOString() }
  const props: FormProps = {
    mode: 'edit', resource: { ...resource, fields: [field] }, submitUrl: resource.url + '/1',
    record: { id: '1', revision: '2', values: { video: '/saved/original' } },
    tusUploads: { video: { endpoint: '/tus', statusUrl: '/status', chunkSize: 100, pending } },
  }
  const editor = createEditor(props, () => {})
  assert.deepEqual(editor.pendingUpload('video'), pending)
  await editor.submit('save')
  assert.deepEqual(requests, [])
  editor.toggleFileRemoval(field)
  editor.adoptPendingUpload('video')
  assert.deepEqual(editor.getState().changed, {})
  assert.equal(editor.getState().values.video, '/saved/original')
  assert.equal(editor.pendingUpload('video'), undefined)
  editor.setFile('video')
  await editor.submit('save')
  assert.deepEqual(requests, [])
  editor.adoptPendingUpload('video')
  await editor.submit('save')
  assert.deepEqual(requests, [{ values: {}, revision: '2', uploads: { video: 'receipt-123' } }])

  const readOnly = createEditor({ ...props, submitUrl: undefined }, () => {})
  readOnly.adoptPendingUpload('video')
  assert.deepEqual(readOnly.getState().tus, {})
  pending.expiresAt = new Date(0).toISOString()
  const expired = createEditor(props, () => {})
  assert.equal(expired.pendingUpload('video'), undefined)
  expired.adoptPendingUpload('video')
  assert.deepEqual(expired.getState().tus, {})
})

test('a saved compressed copy remains visible when new processing is disabled', async t => {
  const fileURL = resource.url + '/1/files/video'
  const copyUrl = fileURL + '?variant=processed'
  const requests = mockRequest(t, [{ status: 200, body: { ready: true, processing: 'ready', copyUrl } }])
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: 'https://example.test' + resource.url + '/1/edit' } } })
  t.after(() => { Reflect.deleteProperty(globalThis, 'window') })

  const editor = createEditor({
    resource, mode: 'edit', submitUrl: resource.url + '/1',
    record: { id: '1', values: { video: fileURL, plain: fileURL } },
    tusUploads: {
      video: { endpoint: '/tus', chunkSize: 1024, statusUrl: fileURL + '/tus-status', processingStatus: true },
      plain: { endpoint: '/tus', chunkSize: 1024, statusUrl: resource.url + '/1/files/plain/tus-status' },
    },
  }, () => {})
  const unsubscribe = editor.subscribe(() => {})
  t.after(unsubscribe)

  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(requests, [{}])
  assert.deepEqual(editor.getState().savedProcessing, { video: { state: 'ready', copyUrl } })
})

test('an immutable file can retry processing without becoming writable', { timeout: 5000 }, async t => {
  const fileURL = resource.url + '/1/files/photo'
  const copyUrl = fileURL + '?variant=processed'
  const requests = mockRequest(t, [
    { status: 200, body: { processing: 'failed', retryable: true } },
    { status: 202, body: { accepted: true } },
    { status: 200, body: { processing: 'pending' } },
    { status: 200, body: { processing: 'ready', copyUrl } },
  ])
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: 'https://example.test' + resource.url + '/1/edit' } } })
  t.after(() => { Reflect.deleteProperty(globalThis, 'window') })

  const photo: FormProps['resource']['fields'][number] = {
    key: 'photo', label: 'Photo', kind: 'text', read: true, create: true, update: false,
    nullable: true, required: false, filter: false,
    upload: { mode: 'multipart', mediaTypes: ['image/png'], maxBytes: 4096 },
  }
  const props: FormProps = {
    resource: { ...resource, fields: [photo] }, mode: 'edit', submitUrl: resource.url + '/1',
    record: { id: '1', revision: '1', values: { photo: fileURL } },
    fileProcessing: { photo: { statusUrl: fileURL + '/processing-status', retryUrl: fileURL + '/processing-retry' } },
  }
  const editor = createEditor(props, () => {})
  assert.deepEqual(formFields(props), [])
  assert.deepEqual(formFields(props, true), [photo])
  assert.equal(editor.fileRemovalState(photo), undefined)
  editor.toggleFileRemoval(photo)
  assert.deepEqual(editor.getState().changed, {})
  const ready = new Promise<void>(resolve => t.after(editor.subscribe(() => {
    if (editor.getState().savedProcessing.photo?.state === 'ready') resolve()
  })))
  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(editor.getState().savedProcessing, { photo: { state: 'failed', retryable: true } })
  await editor.retrySavedProcessing('photo')
  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(editor.getState().savedProcessing, { photo: { state: 'pending' } })
  await ready
  assert.deepEqual(requests, [{}, {}, {}, {}])
  assert.deepEqual(editor.getState().savedProcessing, { photo: { state: 'ready', copyUrl } })
})

test('a hidden or inactive draft survives but is omitted from the update patch', () => {
  const base = { label: 'Title', kind: 'text', read: true, create: true, update: true, nullable: false, required: false, filter: false }
  for (const key of ['visibleWhen', 'editableWhen']) {
    const editor = createEditor({
      mode: 'edit', record: { id: '1', revision: '1', values: { active: true, title: 'Original' } },
      resource: { ...resource, fields: [{ ...base, key: 'active', kind: 'boolean' }, { ...base, key: 'title' }],
        presentation: { rules: { title: { [key]: { field: 'active', equals: 'true' } } } } },
    }, () => {})
    editor.set('title', 'Draft')
    editor.set('active', false)
    assert.deepEqual(editor.getState().changed, { active: false })
    assert.equal(editor.getState().values.title, 'Draft')
    editor.set('active', true)
    assert.deepEqual(editor.getState().changed, { title: 'Draft' })
  }
})

test('a nested save stays on the parent page with its draft and file selection intact', async t => {
  const requests = mockRequest(t, [
    { status: 422, body: { errors: { name: 'Required' } } },
    { status: 409, body: { record: { id: '8', revision: '7', values: { name: 'Changed' } } } },
    { status: 200, body: { saved: true } },
  ])
  const field = { key: 'name', label: 'Name', kind: 'text', read: true, create: true, update: true, required: true, filter: false, nullable: false }
  const parent = createEditor({ mode: 'edit', resource: { ...resource, fields: [field] },
    record: { id: '4', values: { name: 'Old' }, revision: '1' }, submitUrl: '/4' }, () => assert.fail('parent navigation'))
  parent.set('name', 'Unsaved')
  const selected = new File(['photo'], 'image.jpg')
  parent.setFile('photo', selected)
  let saved = 0
  const child = createEditor({ mode: 'edit', nativeForms: true, resource: { ...resource, fields: [field] },
    record: { id: '8', revision: '6', values: { name: 'Desk' } }, submitUrl: '/4/relations/products/records/8' },
    () => assert.fail('child navigation'), undefined, { saved: () => { saved++ }, dismiss: () => assert.fail('dismissed') })
  const release = child.subscribe(() => {})
  child.set('name', '')
  await child.submit('save')
  assert.equal(child.getState().errors.name, 'Required')
  child.set('name', 'Table')
  await child.submit('save')
  assert.equal(child.getState().conflict?.record.revision, '7')
  await child.submit('save', true)
  assert.equal(saved, 1)
  assert.deepEqual(requests.at(-1), { revision: '7', values: { name: 'Table' } })
  assert.equal(parent.getState().files.photo, selected)
  assert.equal(parent.getState().changed.name, 'Unsaved')
  release()
})

test('save and continue editing preserves the list query and follows the server location', async t => {
  const urls: string[] = []
  const visits: string[] = []
  mockRequest(t, [{ status: 200, body: { location: '/admin/categories/8/edit' } }], urls)
  const form = createEditor({
    mode: 'create', resource, hasRelations: true, submitUrl: resource.url, backUrl: resource.url + '?page=2',
  }, target => visits.push(target))
  await form.submit('save', false, true)
  assert.deepEqual(urls, ['/admin/categories?page=2&continue=edit'])
  assert.deepEqual(visits, ['/admin/categories/8/edit'])
})

test('two active drafts share one navigation guard until the last editor closes', t => {
  const events = new EventTarget()
  for (const key of ['window', 'document']) {
    const original = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { configurable: true, value: events })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, key, original)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  let guards = 0
  const router = { visit() {}, on() { guards++; return () => { guards-- } } }
  const props: FormProps = {
    resource: { ...resource, fields: [{ key: 'name', label: 'Name', kind: 'text', read: true, create: true, update: true,
      required: true, filter: false, nullable: false }] }, mode: 'create', submitUrl: resource.url,
  }
  const parent = createEditor(props, () => {}, router)
  const child = createEditor(props, () => {}, router, { saved() {}, dismiss() {} })
  const releaseParent = parent.subscribe(() => {})
  const releaseChild = child.subscribe(() => {})
  parent.set('name', 'Seller')
  child.set('name', 'Product')
  assert.equal(guards, 1)
  releaseChild()
  assert.equal(guards, 1)
  assert.equal(events.dispatchEvent(new Event('beforeunload', { cancelable: true })), false)
  releaseParent()
  assert.equal(guards, 0)
})

test('form-level snapshot errors explain how to recover before listing field errors', async t => {
  const message = 'Reopen the record before saving.'
  mockRequest(t, [{ status: 422, body: {
    errors: { _form: message, name: 'Invalid name.' }, errorCodes: { _form: 'invalid_snapshot' },
  } }])
  const editor = createEditor({
    resource, mode: 'edit', submitUrl: '/categories/7',
    record: { id: '7', snapshot: 'invalid', values: { name: 'Original' } },
  }, () => {})
  editor.set('name', 'New')
  await editor.submit('save')
  assert.equal(editorMessage('en', editor.getState()), message)
  assert.equal(editorMessage('ru', editor.getState()), 'Перед сохранением откройте запись заново.')
  const preview = createEditor({
    resource, mode: 'create', reactive: { url: '/preview', initial: { invalid: { _form: message } } },
  }, () => {})
  assert.equal(editorMessage('ru', preview.getState()), 'Перед сохранением откройте запись заново.')
})

test('a snapshot travels with ordinary edits and cannot be replaced after validation or a conflict', async t => {
  const requests = mockRequest(t, [
    { status: 422, body: { errors: { name: 'Enter a longer name.' } } },
    { status: 409, body: { record: { id: '7', snapshot: 'changed', values: { name: 'Updated elsewhere' } } } },
  ])
  const record = { id: '7', snapshot: 'opening', values: { name: 'Original' } }
  const editor = createEditor({ resource, mode: 'edit', submitUrl: '/categories/7', record }, () => {})
  editor.set('name', 'X')
  await editor.submit('save')
  assert.equal(editor.getState().errors.name, 'Enter a longer name.')
  record.snapshot = 'redirect'
  editor.set('name', 'My draft')
  await editor.submit('save')
  assert.equal(editor.getState().conflict?.reopen, true)
  assert.equal(editor.getState().values.name, 'My draft')
  await editor.submit('save', true)
  assert.deepEqual(requests, [
    { values: { name: 'X' }, snapshot: 'opening' },
    { values: { name: 'My draft' }, snapshot: 'opening' },
  ])
})

test('a native collection edit distinguishes omitted links from clearing and cannot overwrite a conflict', async () => {
  const fields = [{ key: 'products', label: 'Products', kind: 'multiselect', relationMany: true,
    read: true, create: true, update: true, nullable: false, required: false, filter: false }]
  const props: FormProps = {
    resource: { ...resource, fields }, nativeForms: true, mode: 'edit', submitUrl: '/collections/1',
    record: { id: '1', revision: '1', values: { name: 'Old', products: ['7'] } },
  }
  const requests: unknown[] = []
  const visit: Router['visit'] = (_, options) => {
    requests.push(options?.data)
    const result = requests.length === 1 ? { code: 'check_fields', errors: { name: 'Enter a name.' } }
      : { code: 'record_changed', record: { id: '1', revision: '2', values: { products: ['7', '8'] } } }
    options?.onSuccess?.({
      flash: { flintForm: { formId: options.headers?.['X-Flint-Form-Id'], ...result } },
    } as never)
    options?.onFinish?.({} as never)
  }
  const editor = createEditor(props, () => {}, { visit, on: () => () => {} })
  editor.set('name', '')
  await editor.submit('save')
  assert.deepEqual(editor.getState().values.products, ['7'])
  editor.set('name', 'Old')
  editor.set('products', [])
  await editor.submit('save')
  assert.equal(editor.getState().conflict?.reopen, true)
  assert.deepEqual(editor.getState().values.products, [])
  await editor.submit('save', true)
  assert.equal(requests.length, 2)
  assert.deepEqual(requests.map(request => JSON.parse(JSON.stringify(request))), [
    { values: { name: '' }, revision: '1' },
    { values: { products: [] }, revision: '1' },
  ])
})
