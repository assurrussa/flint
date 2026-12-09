import assert from 'node:assert/strict'
import test from 'node:test'
import {
  canEncodePhotoSelection, initialPhotoSelection, movePhotoSelection, outputPhotoSize, resizePhotoSelection,
} from '../src/shared/richTextPhotoGeometry.ts'

test('photo crop uses the actual selected pixels without upscaling', () => {
  const bounds = { width: 600, height: 400 }
  const original = initialPhotoSelection(bounds, 1)
  assert.deepEqual(original, { x: 100, y: 0, width: 400, height: 400 })
  assert.deepEqual(movePhotoSelection(original, bounds, 900, -900),
    { x: 200, y: 0, width: 400, height: 400 })
  assert.deepEqual(outputPhotoSize(original), { width: 400, height: 400 })
})

test('a fixed ratio crop stays inside the photo with the opposite corner fixed', () => {
  const bounds = { width: 600, height: 400 }
  const original = initialPhotoSelection(bounds, 1)
  assert.deepEqual(resizePhotoSelection(original, bounds, 1, [1, 1], -80, 0),
    { x: 100, y: 0, width: 320, height: 320 })
  assert.deepEqual(resizePhotoSelection(original, bounds, 1, [-1, -1], 80, 14),
    { x: 180, y: 80, width: 320, height: 320 })
  assert.deepEqual(resizePhotoSelection(original, bounds, 1, [1, -1], 900, -900),
    original)
})

test('free crop resizes each axis independently and cannot escape the image', () => {
  const bounds = { width: 400, height: 300 }
  const selection = { x: 30, y: 65, width: 140, height: 130 }
  assert.deepEqual(resizePhotoSelection(selection, bounds, 0, [-1, 1], -300, 60),
    { x: 0, y: 65, width: 170, height: 190 })
  assert.deepEqual(resizePhotoSelection(selection, bounds, 0, [1, 1], -500, -500),
    { x: 30, y: 65, width: 1, height: 1 })
})

test('an oversized editor frame is never silently reduced', () => {
  assert.equal(canEncodePhotoSelection({ x: 0, y: 0, width: 4096, height: 4096 }), true)
  const oversized = { x: 0, y: 0, width: 6000, height: 4200 }
  assert.equal(canEncodePhotoSelection(oversized), false)
  assert.deepEqual(outputPhotoSize(oversized), { width: 6000, height: 4200 })
})
