import assert from 'node:assert/strict'
import test from 'node:test'

import type { ListProps } from '../src/shared/contracts.ts'
import { display, entryValue, listFilterURL, listFilters, listResult } from '../src/shared/list.ts'
import {
  formatJSONDraft, formatRange, formatRangeChip, isRangeFilterKind,
  localInputToRFC3339, parseJSONDraft, parseRange, rfc3339ToLocalInput,
} from '../src/shared/temporal.ts'

test('range helpers parse, format and render chips cleanly', () => {
  assert.equal(isRangeFilterKind('int_range'), true)
  assert.equal(isRangeFilterKind('date_range'), true)
  assert.equal(isRangeFilterKind('decimal_range'), true)
  assert.equal(isRangeFilterKind('number_range'), true)
  assert.equal(isRangeFilterKind('text'), false)

  assert.deepEqual(parseRange('100..500'), { from: '100', to: '500' })
  assert.deepEqual(parseRange('100..'), { from: '100', to: '' })
  assert.deepEqual(parseRange('..500'), { from: '', to: '500' })
  assert.deepEqual(parseRange(''), { from: '', to: '' })

  assert.equal(formatRange(' 10 ', ' 20 '), '10..20')
  assert.equal(formatRange('10', ''), '10..')
  assert.equal(formatRange('', '20'), '..20')
  assert.equal(formatRange(' ', ''), '')

  assert.equal(formatRangeChip('100..500'), '100 – 500')
  assert.equal(formatRangeChip('100..'), '≥ 100')
  assert.equal(formatRangeChip('..500'), '≤ 500')
})

test('datetime local input round-trips with UTC RFC3339', () => {
  const original = '2026-05-14T10:30:00Z'
  const local = rfc3339ToLocalInput(original)
  assert.match(local, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/)
  assert.equal(localInputToRFC3339(local), original)
  assert.equal(localInputToRFC3339(''), null)
  assert.equal(rfc3339ToLocalInput('not-a-date'), '')
})

test('JSON draft helpers format objects and distinguish valid vs invalid text', () => {
  assert.equal(formatJSONDraft({ a: 1 }), '{\n  "a": 1\n}')
  assert.equal(formatJSONDraft(null), '')
  assert.deepEqual(parseJSONDraft('{"a":1}'), { valid: true, value: { a: 1 } })
  assert.deepEqual(parseJSONDraft('   '), { valid: true, value: null })
  assert.deepEqual(parseJSONDraft('{bad'), { valid: false, value: '{bad' })
})

test('select filters, range filters, display and entryValue support native types', () => {
  const props: ListProps = {
    resource: {
      key: 'orders', title: 'Orders', url: '/admin/orders', canCreate: false, fields: [],
      filters: [
        {
          key: 'status', label: 'Status', kind: 'select',
          choices: [{ value: 'open', label: 'Open', labels: { ru: 'Открыт' } }],
        },
        { key: 'total', label: 'Total', kind: 'int_range' },
        { key: 'shipDate', label: 'Ship date', kind: 'date_range' },
      ],
    },
    filters: { status: 'open', total: '100..500', shipDate: '2026-01-01..' },
    page: 1, pageSize: 20, total: 1, rows: [],
  }

  const ruFilters = listFilters(props, 'ru')
  assert.equal(ruFilters[0].choices?.[0].label, 'Открыт')

  const result = listResult(props, 'ru', false, false)
  assert.deepEqual(result.activeFilters, [
    { key: 'status', label: 'Status', value: 'Открыт' },
    { key: 'total', label: 'Total', value: '100 – 500' },
    { key: 'shipDate', label: 'Ship date', value: '≥ 2026-01-01' },
  ])

  const form = new FormData()
  form.set('filter.status', 'open')
  form.set('filter.total.from', '50')
  form.set('filter.total.to', '250')
  form.set('filter.shipDate.from', '')
  form.set('filter.shipDate.to', '2026-06-30')
  const url = listFilterURL(props, form)
  const params = new URL(url, 'https://example.test').searchParams
  assert.equal(params.get('filter.status'), 'open')
  assert.equal(params.get('filter.total'), '50..250')
  assert.equal(params.get('filter.shipDate'), '..2026-06-30')

  assert.equal(display({ carrier: 'DHL' }, 'en'), '{"carrier":"DHL"}')
  assert.equal(display([{ id: 1 }], 'en'), '[{"id":1}]')
  assert.notEqual(display('2026-05-14T10:30:00Z', 'en', undefined, undefined, 'datetime'), '—')

  const emptyInput = { value: '' } as HTMLInputElement
  assert.equal(entryValue('date', emptyInput), null)
  assert.equal(entryValue('decimal', emptyInput), null)
  assert.equal(entryValue('float', emptyInput), null)
  assert.equal(entryValue('datetime', emptyInput), null)
})
