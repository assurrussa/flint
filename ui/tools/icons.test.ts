import assert from 'node:assert/strict'
import test from 'node:test'
import { iconName, registerIcons, resolveIcon } from '../src/shared/icons.ts'
import { confirmAction, notify } from '../src/shared/feedback.ts'

test('resolveIcon returns built-in icons and registered custom SVG paths', () => {
  const builtIn = resolveIcon('check')
  assert.equal(builtIn.viewBox, '0 0 24 24')
  assert.equal(builtIn.paths.length, 1)

  registerIcons({
    'brand.spark': 'M12 2L14 10L22 12L14 14L12 22L10 14L2 12L10 10Z',
    'brand.badge': { viewBox: '0 0 16 16', paths: ['M2 2h12v12H2z', 'M5 8h6'] },
  })

  assert.equal(iconName('brand.spark'), 'brand.spark')
  const spark = resolveIcon('brand.spark')
  assert.equal(spark.viewBox, '0 0 24 24')
  assert.deepEqual(spark.paths, ['M12 2L14 10L22 12L14 14L12 22L10 14L2 12L10 10Z'])

  const badge = resolveIcon('brand.badge')
  assert.equal(badge.viewBox, '0 0 16 16')
  assert.equal(badge.paths.length, 2)
})

test('registerIcons rejects unsafe SVG path and viewBox payloads', () => {
  registerIcons({
    'unsafe.script': '<script>alert(1)</script>',
    'unsafe.url': 'M0 0 javascript:alert(1)',
    'unsafe.viewbox': { viewBox: '0 0 24 24" onload="alert(1)', paths: ['M0 0h10'] },
    'unsafe.empty': { paths: [] },
  })

  for (const name of ['unsafe.script', 'unsafe.url', 'unsafe.viewbox', 'unsafe.empty']) {
    assert.equal(iconName(name), undefined)
    assert.deepEqual(resolveIcon(name).paths, [])
  }
})

test('standalone notify and confirmAction degrade safely without DOM when unmounted', async () => {
  assert.doesNotThrow(() => notify({ type: 'info', message: 'Saved' }))
  const confirmed = await confirmAction({ title: 'Delete?', confirmLabel: 'Delete' })
  assert.equal(confirmed, false)
})
