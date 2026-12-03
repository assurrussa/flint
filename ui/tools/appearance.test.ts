import assert from 'node:assert/strict'
import test from 'node:test'

import {
  createProjectEditor, currentAppearance, primaryFillStyle, selectFill,
  type Appearance, type ProjectAppearance,
} from '../src/shared/appearance.ts'

const ocean: ProjectAppearance = { palette: 'ocean', fill: 'palette', start: '', end: '', revision: '1' }

test('primary fill safely handles light, dark and mixed custom colors', () => {
  assert.deepEqual(primaryFillStyle(ocean), {})
  assert.equal(primaryFillStyle({ ...ocean, fill: 'solid', start: '#FFFFFF' })['--flint-custom-foreground'], '#000')
  assert.equal(primaryFillStyle({ ...ocean, fill: 'solid', start: '#191919' })['--flint-custom-foreground'], '#fff')
  const gradient = primaryFillStyle({ ...ocean, fill: 'gradient', start: '#FFFFFF', end: '#000000' })
  assert.equal(gradient['--flint-custom-foreground'], '#fff')
  assert.match(gradient['--flint-custom-fill'], /135deg in srgb, #FFFFFF, #000000/)
  // A 54% black overlay turns white into #757575, sufficient for white text.
  assert.match(gradient['--flint-custom-fill'], /0 0 0 \/ 54%/)
  assert.deepEqual(primaryFillStyle({ ...ocean, fill: 'gradient', start: '#FFFFFF', end: 'invalid' }), {})
})

test('fill reset keeps the selected palette and revision', () => {
  const custom = selectFill({ ...ocean, palette: 'emerald' }, 'gradient')
  assert.equal(custom.start, '#137358')
  assert.equal(custom.end, '#0B4939')
  assert.deepEqual(selectFill(custom, 'palette'), { ...ocean, palette: 'emerald' })
})

function response(body: object, status = 200) {
  return Response.json(body, { status })
}

test('history preserves saved settings and fresher server revisions still apply', async t => {
  const root = { dataset: {}, style: { setProperty() {}, removeProperty() {} } }
  globalThis.document = { documentElement: root, querySelector: () => null } as unknown as Document
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))

  const snapshot: Appearance = { project: ocean, mode: 'system', modeRevision: '0', canEditProject: true }
  currentAppearance.receive(snapshot)
  let complete!: (value: Response) => void
  const request = new Promise<Response>(resolve => { complete = resolve })
  const fetch = t.mock.method(globalThis, 'fetch', () => request)
  const save = currentAppearance.setMode('dark')
  void currentAppearance.setMode('light')
  currentAppearance.receive(snapshot)
  assert.equal(currentAppearance.getState().mode, 'dark')
  assert.equal(fetch.mock.callCount(), 1)
  complete(response({ mode: 'dark', modeRevision: '1' }))
  await save
  currentAppearance.receive(snapshot)
  assert.equal(currentAppearance.getState().mode, 'dark')
  currentAppearance.receive({ ...snapshot, mode: 'light', modeRevision: '2' })
  assert.equal(currentAppearance.getState().mode, 'light')

  const editor = createProjectEditor(snapshot.project)
  editor.set({ palette: 'violet' })
  const emer = { ...ocean, palette: 'emerald', revision: '2' } as const
  const vio = { ...ocean, palette: 'violet', revision: '3' } as const
  const bodies: string[] = []
  fetch.mock.mockImplementation((_url, options) => {
    bodies.push(options?.body as string)
    return Promise.resolve(bodies.length === 1 ? response({ project: emer }, 409) : response({ project: vio }))
  })
  await editor.submit()
  assert.equal(editor.getState().draft.palette, 'violet')
  assert.equal(editor.getState().conflict?.palette, 'emerald')
  assert.equal(currentAppearance.getState().project.palette, 'emerald')
  await editor.submit(true)
  assert.equal(JSON.parse(bodies[1]).revision, '2')
  currentAppearance.receive(snapshot)
  assert.equal(currentAppearance.getState().project.palette, 'violet')
})
