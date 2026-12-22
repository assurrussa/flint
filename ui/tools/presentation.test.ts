import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'

import type { Field, FormProps, Resource } from '../src/shared/contracts.ts'
import { formSections, hasFormReturnLink, previewField, recordTitle, watchPreview } from '../src/shared/presentation.ts'

function field(key: string, options: Partial<Field> = {}): Field {
  return { key, label: key, kind: 'text', read: true, create: true, update: true, nullable: false,
    required: false, filter: false, ...options }
}

function resource(fields: Field[]): Resource {
  return { key: 'products', title: 'Products', url: '/panel/products', canCreate: true, fields,
    presentation: {
      titleField: 'name', previewField: 'photo',
      tabs: [
        { key: 'product', title: 'Product', titles: { ru: 'Товар' }, fields: ['name', 'photo'] },
        { key: 'relations', title: 'Relations', fields: ['seller'] },
      ],
    },
  }
}

await ensureLocale('ru')

test('the editor keeps a fallback link unless an ancestor already returns to the list', () => {
  const props: FormProps = { mode: 'create', resource: resource([]), backUrl: '/panel/products?search=lamp',
    breadcrumbs: [{ title: 'Products', url: '/panel/products' }, { title: 'New' }] }
  assert.equal(hasFormReturnLink(props), false)
  props.slots = { breadcrumbs: [{ id: 'flint.breadcrumbs' }] }
  assert.equal(hasFormReturnLink(props), true)
  props.breadcrumbs = [{ title: 'Products', url: props.backUrl }, { title: 'New' }]
  assert.equal(hasFormReturnLink(props), true)
  props.breadcrumbs.pop()
  assert.equal(hasFormReturnLink(props), false)
})

test('tabs retain undeclared fields and respect the controls available to each operation', () => {
  const props: FormProps = { mode: 'create', resource: resource([
    field('name'), field('seller', { create: false }), field('code'),
    field('internal', { read: false, create: false, update: false }),
  ]) }
  const create = formSections(props, 'ru')
  assert.deepEqual(create.map(group => group.fields.map(item => item.key)), [['code'], ['name']])
  assert.equal(create[1].label, 'Товар')
  const edit = formSections({ ...props, mode: 'edit' }, 'en')
  assert.deepEqual(edit.map(group => group.label), ['General', 'Product', 'Relations'])
  assert.equal(edit[2].fields[0], props.resource.fields[1])
  delete props.resource.presentation
  assert.deepEqual(formSections(props, 'en').map(group => group.fields.map(item => item.key)), [['name', 'code']])
})

test('tabs explain blocked saves, prioritize upload failures and clear when ready', () => {
  const props: FormProps = { mode: 'edit', resource: resource([field('name'), field('photo'), field('seller')]) }
  const file = { name: 'file.mp4', percent: 100 }
  const finalizing = { ...file, step: 'finalizing' as const }
  const [product, seller] = formSections(props, 'en', {
    name: { ...file, step: 'failed' }, photo: finalizing, seller: { ...file, step: 'uploading' },
  })
  assert.deepEqual(product.upload, { label: 'Upload failed', failed: true })
  assert.deepEqual(seller.upload, { label: 'Uploading file', failed: false })
  assert.deepEqual(formSections(props, 'ru', { photo: finalizing })[0].upload,
    { label: 'Завершаем загрузку', failed: false })
  assert.equal(formSections(props, 'en', { photo: { ...file, step: 'ready' } })[0].upload, undefined)
})

test('record headings and image previews respect visibility and file processing state', () => {
  const name = field('name')
  const photo = field('photo', { update: false, upload: {
    mode: 'multipart', preview: 'image', mediaTypes: ['image/png'], maxBytes: 1024,
  } })
  const props: FormProps = { mode: 'edit', resource: resource([name, photo]),
    record: { id: '3', values: { name: 'Lamp' } } }
  assert.equal(recordTitle(props.resource, props.record), 'Lamp')
  assert.equal(previewField(props.resource, formSections(props, 'en')[0]), undefined)
  props.fileProcessing = { photo: { statusUrl: '/panel/status' } }
  const section = formSections(props, 'en')[0]
  assert.equal(previewField(props.resource, section), photo)
  name.read = false
  photo.hideOnDetail = true
  assert.equal(recordTitle(props.resource, props.record), undefined)
  assert.equal(previewField(props.resource, section), undefined)
})

test('disposal revokes a draft image URL and arbitrary remote previews stay empty', async () => {
  let src = ''
  const show = (url: string) => { src = url }
  watchPreview(undefined, 'https://example.test/file', show)
  assert.equal(src, '')
  const dispose = watchPreview(new File(['draft'], 'product.png'), undefined, show)
  assert.equal(await (await fetch(src)).text(), 'draft')
  dispose?.()
  await assert.rejects(fetch(src))
})

test('per-operation layouts preserve general fields, conditions, and independent group columns', () => {
  const props: FormProps = { mode: 'edit', resource: resource([field('active', { kind: 'boolean' }), field('name'), field('title')]) }
  const visible = { field: 'active', equals: 'true' }
  props.resource.presentation = {
    editLayout: { size: 'lg', columns: 2, tabs: [{ key: 'details', title: 'Details', fields: ['active'],
      sections: [{ title: 'Info', titles: {ru: 'Данные'}, columns: 3, fields: ['title'], collapsible: true, collapsed: true }] }] },
    rules: { title: { visibleWhen: visible, requiredWhen: visible } },
  }
  const groups = formSections(props, 'ru', {}, { active: false })
  assert.equal(groups[0].fields[0].key, 'name')
  assert.equal(groups[1].groups[0].columns, 2)
  const section = groups[1].groups[1]
  assert.equal(section.title, 'Данные')
  assert.equal(section.columns, 3)
  assert.equal(section.fields[0].inactive, true)
  assert.equal(section.fields[0].concealed, true)
  assert.equal(formSections(props, 'ru', {}, { active: true })[1].groups[1].fields[0].required, true)
  assert.equal(formSections({ ...props, mode: 'create' }, 'en').length, 1)
})

test('numeric conditions use the same canonical int64 text as the server', () => {
  const props: FormProps = { mode: 'create', resource: resource([field('id', { kind: 'integer' }), field('note')]) }
  props.resource.presentation = {
    rules: { note: { visibleWhen: { field: 'id', equals: '9007199254740993' } } },
  }
  const controls = (id: string) => formSections(props, 'en', {}, { id })[0].fields[1]
  assert.equal(controls('+09007199254740993').concealed, false)
  assert.equal(controls('9007199254740992').concealed, true)
})
