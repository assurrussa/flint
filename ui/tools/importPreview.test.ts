import { ensureLocale } from '../src/shared/locale.ts'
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

await ensureLocale('ru')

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
  const stage = () => view().stages.filter(step => step.current).map(step => step.label)
  assert.deepEqual(stage(), ['Mapping'])
  assert.equal(view().stages.some(step => step.label === 'Results'), false)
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
  assert.deepEqual(stage(), ['Review'])
  assert.equal(view().needsCorrection, true)
  assert.deepEqual(view().rows?.map(row => row.number), [5, 7])
  assert.deepEqual(view().errors, [{ number: 5, field: 'Название', message: 'Значение уже используется.' }])
  assert.equal(controller.getState().preview?.total, 53)
  assert.equal(controller.getState().preview?.errorCount, 101)
  controller.assign('price', 0)
  assert.deepEqual(stage(), ['Mapping'])
  assert.equal(view().needsCorrection, false)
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

const writable = { ...options, applyUrl: '/panel/products/import/apply' }
const valid = {
  ...result, confirmation: 'signed-preview', total: 3, create: 1, update: 2, invalid: 0, conflicts: 0,
  rows: [result.rows[0]], errorCount: 0, errors: [],
}
const report = {
  total: 3, created: 1, updated: 1, unchanged: 1, errors: [],
  rows: [{ number: 2, status: 'created' }, { number: 4, status: 'updated' }, { number: 8, status: 'unchanged' }],
}

test('writes require opt-in, complete and clean counts, confirmation and unchanged mapping', async t => {
  let confirmations = 0
  let checked: unknown = valid
  const prompt = async () => { confirmations++; return false }
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    assert.equal(url, options.url)
    return Response.json(checked)
  })
  const readOnly = createImportPreview(options, prompt)
  await readOnly.select(file)
  await readOnly.apply()
  assert.equal(importView(readOnly.getState(), options, 'en').canApply, false)
  const controller = createImportPreview(writable, prompt)
  const canApply = () => importView(controller.getState(), writable, 'en').canApply
  for (const patch of [{ confirmation: '' }, { invalid: 1 }, { conflicts: 1 }, { errorCount: 1 }, { total: 53 }, { ...columns }]) {
    checked = { ...valid, ...patch }
    await controller.select(file)
    assert.equal(canApply(), false)
    await controller.apply()
  }
  checked = valid
  await controller.select(file)
  assert.equal(canApply(), true)
  controller.assign('name', 0)
  assert.equal(canApply(), false)
  await controller.apply()
  assert.equal(confirmations, 0)
  controller.assign('name', 1)
  await controller.preview()
  await controller.apply()
  assert.equal(confirmations, 1)
  assert.equal(canApply(), true)
})

test('apply locks dialog, prevents duplicate requests and refreshes only after closing a successful report', async t => {
  const forms: FormData[] = []
  let answer!: (response: Response) => void
  let promptCount = 0
  const controller = createImportPreview(writable, async prompt => {
    assert.equal(prompt.message, 'Entire file · Create 1 · Update 2')
    promptCount++
    return true
  })
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    if (url === options.url) return Response.json(valid)
    assert.equal(url, writable.applyUrl)
    assert.equal(init.method, 'POST')
    forms.push(init.body as FormData)
    return new Promise(resolve => { answer = resolve })
  })
  await controller.select(file)
  const pending = controller.apply()
  await controller.apply()
  assert.equal(promptCount, 1)
  assert.equal(controller.getState().applying, true)
  controller.assign('name', 0)
  await controller.select(undefined)
  await controller.preview()
  await controller.apply()
  let refresh: boolean | undefined
  controller.close(value => { refresh = value })
  assert.equal(refresh, undefined)
  assert.equal(forms.length, 1)
  assert.equal(forms[0].get('file'), file)
  assert.equal(forms[0].get('format'), 'csv')
  assert.deepEqual(JSON.parse(String(forms[0].get('mapping'))), valid.mapping)
  assert.equal(forms[0].get('confirmation'), valid.confirmation)
  answer(Response.json(report))
  await pending
  const state = controller.getState()
  assert.equal(state.preview, undefined)
  assert.equal(state.columns, undefined)
  assert.equal(state.report?.unchanged, 1)
  const view = importView(state, writable, 'ru')
  assert.equal(view.canApply, false)
  assert.deepEqual(view.rows?.map(row => [row.number, row.label]), [[2, 'Создано'], [4, 'Обновлено'], [8, 'Без изменений']])
  controller.close(value => { refresh = value })
  assert.equal(refresh, true)
  await controller.apply()
  assert.equal(forms.length, 1)
})

test('lost or malformed apply responses allow only a manual retry of the same operation', async t => {
  const forms: FormData[] = []
  let prompts = 0
  const controller = createImportPreview(writable, async () => { prompts++; return true })
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    if (url === options.url) return Response.json(valid)
    forms.push(init.body as FormData)
    if (forms.length === 1) throw new Error('response lost')
    if (forms.length === 2) return Response.json({ ...report, rows: [report.rows[0]] })
    if (forms.length === 3) return Response.json({ ...report, updated: 2 })
    return Response.json(report)
  })
  await controller.select(file)
  for (let i = 1; i < 4; i++) {
    await controller.apply()
    assert.equal(controller.getState().retry, true)
    assert.equal(controller.getState().report, undefined)
    assert.equal(forms.length, i)
    controller.assign('name', 2)
    await controller.select(new File(['other'], 'other.xlsx'))
    await controller.preview()
    assert.equal(controller.getState().retry, true)
  }
  await controller.apply()
  assert.equal(prompts, 1)
  assert.equal(forms.length, 4)
  for (const body of forms) {
    assert.equal(body.get('confirmation'), valid.confirmation)
    assert.equal(body.get('file'), file)
    assert.deepEqual(JSON.parse(String(body.get('mapping'))), valid.mapping)
  }
  assert.deepEqual(controller.getState().report, report)
})

test('temporary HTTP failures never discard the confirmation needed to retrieve a committed result', async t => {
  const failures = [503, 408, 429, 502]
  const sent: FormData[] = []
  let prompts = 0
  const controller = createImportPreview(writable, async () => { prompts++; return true })
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    if (url === options.url) return Response.json(valid)
    sent.push(init.body as FormData)
    const status = failures[sent.length - 1]
    return status ? new Response('Upstream unavailable', { status }) : Response.json(report)
  })
  await controller.select(file)
  for (const status of failures) {
    await controller.apply()
    assert.equal(controller.getState().retry, true, String(status))
    assert.equal(importView(controller.getState(), writable, 'en').locked, true)
    let refresh: boolean | undefined
    controller.close(value => { refresh = value })
    assert.equal(refresh, true)
  }
  await controller.apply()
  assert.equal(prompts, 1)
  assert.equal(sent.length, failures.length + 1)
  for (const body of sent) {
    assert.equal(body.get('confirmation'), valid.confirmation)
    assert.equal(body.get('file'), file)
    assert.deepEqual(JSON.parse(String(body.get('mapping'))), valid.mapping)
  }
  assert.deepEqual(controller.getState().report, report)
})

test('conflicts show a rollback report and require a fresh preview before applying again', async t => {
  const controller = createImportPreview(writable, async () => true)
  const rollback = { total: 3, created: 0, updated: 0, unchanged: 0,
    rows: report.rows.map(({ number }) => ({ number, status: number === 4 ? 'conflict' : 'not_applied' })),
    errors: [{ number: 4, field: 'name', message: 'Name already reserved.', code: 'unique_conflict' }],
  }
  let calls = 0
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    calls++
    if (url === options.url) return Response.json(valid)
    return Response.json({ code: 'import_stale', message: 'Preview again.', report: rollback }, { status: 409 })
  })
  await controller.select(file)
  await controller.apply()
  const view = importView(controller.getState(), writable, 'ru')
  assert.equal(view.canApply, false)
  assert.equal(view.committed, false)
  assert.deepEqual(view.rows?.map(row => row.label), ['Не применено', 'Конфликт', 'Не применено'])
  assert.equal(view.errorCount, 1)
  assert.deepEqual(view.errors, [{ number: 4, field: 'Название', message: 'Значение уже используется.' }])
  await controller.apply()
  assert.equal(calls, 2)
  await controller.preview()
  assert.equal(controller.getState().report, undefined)
  assert.equal(importView(controller.getState(), writable, 'ru').canApply, true)
})

test('a rejected import reports all errors even when diagnostics are capped at 100', async t => {
  const controller = createImportPreview(writable, async () => true)
  const rows = Array.from({ length: 101 }, (_, i) => ({ number: i + 2, status: 'invalid' }))
  const errors = rows.slice(0, 100).map(({ number }) => ({
    number, field: 'name', code: 'unavailable_relation', message: 'No available record matches this value.',
  }))
  const rollback = { total: rows.length, created: 0, updated: 0, unchanged: 0, rows, errors, errorCount: rows.length }
  t.mock.method(globalThis, 'fetch', async (url: string) => url === options.url
    ? Response.json({ ...valid, create: rows.length, update: 0, total: rows.length })
    : Response.json({ code: 'import_stale', message: 'Preview again.', report: rollback }, { status: 409 }))
  await controller.select(file)
  await controller.apply()
  const view = importView(controller.getState(), writable, 'en')
  assert.equal(view.errorCount, 101)
  assert.equal(view.errors?.length, 100)
})

test('report pagination covers rows beyond the preview while retaining source numbers', async t => {
  const controller = createImportPreview(writable, async () => true)
  const rows = Array.from({ length: 51 }, (_, index) => ({ number: index * 2 + 2, status: 'created' }))
  t.mock.method(globalThis, 'fetch', async (url: string) => Response.json(url === options.url
    ? { ...valid, create: 51, update: 0, total: 51 }
    : { ...report, created: 51, updated: 0, unchanged: 0, total: 51, rows }))
  await controller.select(file)
  await controller.apply()
  const view = () => importView(controller.getState(), writable, 'en')
  assert.equal(view().pageCount, 3)
  assert.equal(view().rows?.length, 25)
  controller.page(3)
  controller.page(4)
  assert.deepEqual(view().rows?.map(row => row.number), [102])
  controller.page(2)
  assert.equal(view().rows?.[0].number, 52)
})

test('confirmation is bound to the preview open when the prompt was shown', async t => {
  let resolve!: (approved: boolean) => void
  const controller = createImportPreview(writable, () => new Promise(answer => { resolve = answer }))
  let requests = 0
  t.mock.method(globalThis, 'fetch', async () => {
    requests++
    return Response.json(valid)
  })
  await controller.select(file)
  const pending = controller.apply()
  controller.assign('name', 0)
  resolve(true)
  await pending
  assert.equal(requests, 1)
  assert.equal(controller.getState().preview, undefined)
})

test('denied access clears the preview and its confirmation without refreshing', async t => {
  const controller = createImportPreview(writable, async () => true)
  t.mock.method(globalThis, 'fetch', async (url: string) => url === options.url
    ? Response.json(valid)
    : Response.json({ message: 'Access denied.' }, { status: 403 }))
  await controller.select(file)
  await controller.apply()
  const state = controller.getState()
  assert.equal(state.preview, undefined)
  assert.equal(state.report, undefined)
  assert.equal(state.error, 'Access denied.')
  assert.equal(importView(state, writable, 'en').canApply, false)
  controller.close(refresh => assert.equal(refresh, false))
})

test('denied access after a lost response blocks further retries but still refreshes on close', async t => {
  const controller = createImportPreview(writable, async () => true)
  let attempts = 0
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    if (url === options.url) return Response.json(valid)
    if (++attempts === 1) throw new Error('response lost')
    return Response.json({ message: 'Access denied.' }, { status: 403 })
  })
  await controller.select(file)
  await controller.apply()
  assert.equal(controller.getState().retry, true)
  await controller.apply()
  assert.equal(controller.getState().preview, undefined)
  assert.equal(controller.getState().error, 'Access denied.')
  assert.equal(importView(controller.getState(), writable, 'en').canApply, false)
  await controller.apply()
  assert.equal(attempts, 2)
  let refresh: boolean | undefined
  controller.close(value => { refresh = value })
  assert.equal(refresh, true)
})
