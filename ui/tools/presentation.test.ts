import assert from 'node:assert/strict'
import test from 'node:test'

import type { Field, FormProps, Resource } from '../src/shared/contracts.ts'
import { formSections, previewField, recordTitle, watchPreview } from '../src/shared/presentation.ts'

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
