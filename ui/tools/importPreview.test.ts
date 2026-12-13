import assert from 'node:assert/strict'
import test from 'node:test'

import { createImportPreview, importView } from '../src/shared/importPreview.ts'

const options = { url: '/panel/products/import/preview', formats: ['csv', 'xlsx'], maxBytes: 5 << 20 }
const file = new File(['Title,price\nLamp,10'], 'catalog.CSV')
const columns = {
  headers: ['Title', 'price'], sample: ['Lamp', '10'], mapping: { price: 2 }, ready: false,
  fields: [{ key: 'name', label: 'Product', labels: { ru: 'Название' } }, { key: 'price', label: 'Price' }],
}
const result = {
  ...columns, ready: true, mapping: { name: 1, price: 2 },
  total: 53, create: 32, update: 1, conflicts: 10, invalid: 10,
  rows: [
    { number: 2, values: { name: 'Lamp', price: '10' }, status: 'create' },
    { number: 5, values: { name: 'Desk', price: '99' }, status: 'conflict' },
    { number: 7, values: { name: 'Desk', price: 'bad' }, status: 'invalid' },
  ],
  errorCount: 101,
  errors: [{ number: 5, field: 'name', code: 'unique_conflict', message: 'Value already in use.' }],
}

test('import previews retain the selected file and send explicit one-based mappings only after assignment', async t => {
  const controller = createImportPreview(options)
  const forms: FormData[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    assert.equal(url, options.url)
    assert.equal(init.method, 'POST')
    assert.ok(init.body instanceof FormData)
    forms.push(init.body)
    return Response.json(forms.length === 1 ? columns : result)
  })
  await controller.select(file)
  const view = () => importView(controller.getState(), options, 'ru')
  assert.equal(forms[0].has('mapping'), false)
  assert.equal(forms[0].get('format'), 'csv')
  assert.equal(view().complete, false)
  assert.equal(view().fields[1].sample, '10')
  assert.equal(view().rows, undefined)
  controller.assign('name', 2) // release the column previously assigned to price
  assert.deepEqual(controller.getState().columns?.mapping, { name: 2 })
  controller.assign('unknown', 1)
  controller.assign('price', 3)
  await controller.preview()
  assert.equal(forms.length, 1)
  controller.assign('name', 1)
  controller.assign('price', 2)
  assert.equal(view().complete, true)
  assert.equal(view().fields[0].sample, 'Lamp')
  await controller.preview()
  assert.deepEqual(JSON.parse(String(forms[1].get('mapping'))), { name: 1, price: 2 })
  assert.equal(forms[1].get('file'), file)
  controller.filter(true)
  assert.deepEqual(view().rows?.map(row => row.number), [5, 7])
  assert.deepEqual(view().errors, [{ number: 5, field: 'Название', message: 'Значение уже используется.' }])
  assert.equal(controller.getState().preview?.total, 53)
  assert.equal(controller.getState().preview?.errorCount, 101)
  controller.assign('price', 0)
  assert.equal(view().complete, false)
  assert.equal(view().errors, undefined)
  assert.equal(controller.getState().preview, undefined)
  assert.equal(controller.getState().issuesOnly, false)
})

test('replacing a file with too few columns enables manual mapping', async t => {
  const controller = createImportPreview(options)
  const short = {
    fields: [...columns.fields, { key: 'sku', label: 'SKU' }, { key: 'seller', label: 'Seller' }],
    headers: ['name', 'price', 'sku'], sample: ['Lamp', '10', '0012'],
    mapping: { name: 1, price: 2, sku: 3 }, ready: false,
  }
  const replacement = {
    ...short, headers: [...short.headers, 'Vendor'], sample: [...short.sample, 'Northwind Works'],
  }
  const responses = [short, replacement]
  t.mock.method(globalThis, 'fetch', async () => Response.json(responses.shift()))
  const view = (lang: 'en' | 'ru') => importView(controller.getState(), options, lang)
  await controller.select(new File(['name,price,sku\nLamp,10,0012'], 'short.csv'))
  assert.equal(view('en').complete, false)
  assert.equal(view('en').columnError, 'Too few columns. Choose a file with at least 4 columns.')
  assert.equal(view('ru').columnError, 'Недостаточно столбцов. Выберите файл, в котором их не меньше 4.')
  await controller.preview()
  assert.equal(responses.length, 1)
  await controller.select(new File(['name,price,sku,Vendor\nLamp,10,0012,Northwind Works'], 'corrected.csv'))
  assert.equal(view('en').columnError, undefined)
  assert.equal(view('en').complete, false)
  controller.assign('seller', 4)
  assert.equal(view('en').complete, true)
})

test('the error list localizes typed values, relation failures and limits while retaining custom errors', async t => {
  const controller = createImportPreview(options)
  const errors = [
    { code: 'invalid_value', message: 'Provide a valid integer value.' },
    { code: 'unavailable_relation', message: 'No available record matches this value.' },
    { code: 'validation_failed', message: 'Enter a price from 0 to 1,000,000,000 kopecks.' },
    { code: 'import_max_length', message: 'Use at most 10 characters.', params: { limit: 10 } },
    { code: 'import_max_length', message: 'Use at most 255 characters.', params: { limit: 255 } },
    { code: 'validation_failed', message: 'Custom host message.' },
  ].map((error, i) => ({ ...error, number: i + 2, field: 'price' }))
  t.mock.method(globalThis, 'fetch', async () => Response.json({ ...result, errors }))
  await controller.select(file)
  const messages = (lang: 'en' | 'ru') => importView(controller.getState(), options, lang).errors?.map(error => error.message)
  assert.deepEqual(messages('en'), errors.map(error => error.message))
  assert.deepEqual(messages('ru'), [
    'Укажите целое число.', 'Среди доступных записей нет такого значения.',
    'Введите цену от 0 до 1 000 000 000 копеек.',
    'Максимальное число символов — 10.', 'Максимальное число символов — 255.', 'Custom host message.',
  ])
})

test('closing, remapping or replacing the import cancels stale previews even if a response arrives later', async t => {
  const controller = createImportPreview(options)
  const requests: { resolve: (response: Response) => void, signal: AbortSignal }[] = []
  t.mock.method(globalThis, 'fetch', async (_: string, init: RequestInit) =>
    new Promise<Response>(resolve => requests.push({ resolve, signal: init.signal! })))
  const first = controller.select(file)
  const second = controller.select(new File(['new'], 'data.xlsx'))
  assert.equal(requests[0].signal.aborted, true)
  requests[1].resolve(Response.json(result))
  await second
  requests[0].resolve(Response.json(columns))
  await first
  assert.equal(controller.getState().preview?.total, 53)
  const remap = controller.preview()
  controller.assign('name', 2)
  assert.equal(requests[2].signal.aborted, true)
  requests[2].resolve(Response.json(result))
  await remap
  assert.equal(controller.getState().preview, undefined)
  const closing = controller.select(file)
  controller.dispose()
  assert.equal(requests[3].signal.aborted, true)
  requests[3].resolve(Response.json(result))
  await closing
  assert.deepEqual(controller.getState(), createImportPreview(options).getState())
})

test('import limits, server errors and malformed responses never leave an old preview visible', async t => {
  const controller = createImportPreview({ ...options, maxBytes: file.size })
  const responses = [
    Response.json(result),
    Response.json({ message: 'Check your file.', code: 'invalid_import' }, { status: 422 }),
    new Response('sign in'),
    Response.json(result),
  ]
  t.mock.method(globalThis, 'fetch', async () => responses.shift())
  await controller.select(new File([''], 'unsupported.xls'))
  assert.equal(controller.getState().hasFile, false)
  await controller.select(new File([file, '\n'], 'oversize.csv'))
  assert.equal(controller.getState().hasFile, false)
  assert.equal(responses.length, 4)
  await controller.select(file)
  assert.equal(controller.getState().preview?.total, 53)
  await controller.preview()
  assert.equal(controller.getState().error, 'Check your file.')
  assert.equal(controller.getState().preview, undefined)
  await controller.preview()
  assert.ok(controller.getState().error)
  assert.equal(controller.getState().busy, false)
  await controller.preview()
  assert.equal(controller.getState().error, undefined)
  assert.equal(controller.getState().preview?.total, 53)
})

test('malformed JSON cannot replace the current mapping or crash either preview renderer', async t => {
  const controller = createImportPreview(options)
  const invalid = [
    { fields: 'name' }, { fields: [null] }, { headers: 'name' }, { sample: [null, null] },
    { mapping: [] }, { mapping: { name: 1, price: 1 } }, { mapping: { name: 99, price: 2 } },
    { rows: [null] }, { rows: [{ ...result.rows[0], values: null }] },
    { rows: [{ ...result.rows[0], status: 'unknown' }] }, { errors: [null] },
    { errors: [{ ...result.errors[0], message: {} }] }, { total: {} },
  ]
  const responses = [result, ...invalid.map(patch => ({ ...result, ...patch })), result]
  t.mock.method(globalThis, 'fetch', async () => Response.json(responses.shift()))
  await controller.select(file)
  const before = controller.getState().columns
  for (const patch of invalid) {
    await controller.preview()
    const state = controller.getState()
    assert.equal(state.error, 'Could not load the import preview.', JSON.stringify(patch))
    assert.equal(state.columns, before)
    assert.equal(importView(state, options, 'ru').rows, undefined)
  }
  await controller.preview()
  assert.equal(controller.getState().error, undefined)
  assert.equal(controller.getState().preview?.total, 53)
})

test('a proxy upload limit without a JSON body shows the file limit message', async t => {
  const controller = createImportPreview(options)
  t.mock.method(globalThis, 'fetch', async () => new Response('Payload too large', { status: 413 }))
  await controller.select(file)
  assert.equal(controller.getState().error, 'The import exceeds the configured limits.')
  assert.equal(controller.getState().busy, false)
})
