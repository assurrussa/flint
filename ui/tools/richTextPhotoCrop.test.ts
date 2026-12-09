import assert from 'node:assert/strict'
import test from 'node:test'
import { photoCropBox } from '../src/shared/richTextPhotoGeometry.ts'

test('photo crop preserves the chosen ratio without upscaling', () => {
  assert.deepEqual(photoCropBox(600, 400, 1024, 1024, .5),
    { x: 100, y: 0, cropWidth: 400, cropHeight: 400, width: 400, height: 400 })
  assert.deepEqual(photoCropBox(3200, 2400, 1280, 720, 1),
    { x: 0, y: 600, cropWidth: 3200, cropHeight: 1800, width: 1280, height: 720 })
  assert.equal(photoCropBox(3200, 1600, 1200, 900, 0).x, 0)
})
