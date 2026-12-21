import assert from 'node:assert/strict'
import test from 'node:test'

import {
  appearanceStyle, backgroundIntensity, createProjectEditor, currentAppearance, fillSource, palettes, primaryFillStyle, selectBackground, selectFill,
  type Appearance, type ProjectAppearance,
} from '../src/shared/appearance.ts'
import { presets } from '../src/shared/display.ts'
import { gradientControls, selectSpeed } from '../src/shared/buttonGradients.ts'

const ocean: ProjectAppearance = { palette: 'ocean', fill: 'palette', start: '', end: '', revision: '1' }

test('gradient motion requires a valid gradient and an explicit speed', () => {
  const controls = gradientControls(ocean)
  assert.equal(controls.choices.length, 4)
  assert.equal(controls.animated, false)
  const project = { ...ocean, ...controls.choices[0].patch }
  const key = '--flint-gradient-duration'
  assert.equal(appearanceStyle(project)[key], '6s')
  const fast = { ...project, ...selectSpeed(project, 'fast') }
  assert.equal(appearanceStyle(fast)[key], '2.5s')
  for (const fill of ['palette', 'solid'] as const) assert.equal(appearanceStyle(selectFill(fast, fill))[key], undefined)
  assert.equal(appearanceStyle({ ...fast, end: 'invalid' })[key], undefined)
  const editor = createProjectEditor(fast)
  editor.set(selectSpeed(fast, 'static'))
  assert.equal(editor.getState().dirty, true)
  assert.equal(appearanceStyle(editor.getState().draft)[key], undefined)
  editor.discard()
  assert.equal(editor.getState().dirty, false)
})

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

test('Flint is the new default while stored palettes keep their overrides until reset', async () => {
  assert.deepEqual(Object.keys(palettes), ['flint', 'ocean', 'graphite', 'emerald', 'violet', 'mono'])
  assert.equal(currentAppearance.getState().project.palette, 'flint')
  const saved = { ...ocean, dark: { accent: '#FFFFFF' } }
  const editor = createProjectEditor(saved)
  assert.equal(fillSource(saved, 'light'), 'Using the {palette} palette')
  assert.equal(fillSource(saved, 'dark'), 'Using the accent for this mode')
  const custom = selectFill(saved, 'solid')
  assert.equal(fillSource(custom, 'dark'), 'Applies to both modes')
  assert.equal(selectFill(custom, 'palette').dark?.accent, '#FFFFFF')
  await editor.reset()
  assert.equal(editor.getState().draft.palette, 'flint')
  assert.equal(editor.getState().dirty, true)
  editor.discard()
  assert.deepEqual(editor.getState().draft, saved)
})

test('new Flint fills use the palette accent and keep existing project colors', () => {
  const project: ProjectAppearance = { ...ocean, palette: 'flint', light: { accent: '#137358' } }
  const gradient = selectFill(project, 'gradient')
  assert.equal(gradient.start, '#08756F')
  assert.equal(gradient.end, '#115D78')
  assert.equal(selectFill(project, 'solid').start, gradient.start)
  assert.deepEqual(selectFill(gradient, 'palette'), project)
  const saved = { ...gradient, start: '#BE123C', end: '#E11D48' }
  assert.deepEqual(selectFill(saved, 'gradient'), saved)
})

test('fill reset keeps the selected palette and revision', () => {
  const custom = selectFill({ ...ocean, palette: 'emerald' }, 'gradient')
  assert.equal(custom.start, '#137358')
  assert.equal(custom.end, '#0B4939')
  assert.deepEqual(selectFill(custom, 'palette'), { ...ocean, palette: 'emerald' })
})

test('invalid HEX stays in the draft, uses the palette preview and blocks saving', async t => {
  const fetch = t.mock.method(globalThis, 'fetch')
  const editor = createProjectEditor(ocean)
  editor.set(selectFill(ocean, 'solid'))
  assert.equal(editor.getState().dirty, true)

  for (const start of ['#12', '#0af', '#00000x', '#000000\n']) {
    editor.set({ start })
    assert.equal(editor.getState().draft.start, start)
    assert.equal(editor.getState().invalidColors.start, true)
    assert.deepEqual(primaryFillStyle(editor.getState().draft), {})
    await editor.submit()
  }

  assert.equal(fetch.mock.callCount(), 0)
  editor.set({ start: '#FDE047' })
  assert.equal(editor.getState().invalidColors.start, false)
  assert.equal(primaryFillStyle(editor.getState().draft)['--flint-custom-foreground'], '#000')
  editor.discard()
  assert.deepEqual(editor.getState().draft, ocean)
  assert.equal(editor.getState().dirty, false)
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
  const emer = { ...ocean, palette: 'emerald', design: { font: 'classic' }, revision: '2' } as const
  const vio = { ...ocean, palette: 'violet', revision: '3' } as const
  const bodies: string[] = []
  fetch.mock.mockImplementation((_url, options) => {
    bodies.push(options?.body as string)
    return Promise.resolve(bodies.length === 1 ? response({ project: emer }, 409) : response({ project: vio }))
  })
  await editor.submit()
  assert.equal(editor.getState().draft.palette, 'violet')
  assert.equal(editor.getState().dirty, true)
  assert.equal(editor.getState().conflict?.palette, 'emerald')
  assert.equal(currentAppearance.getState().project.palette, 'emerald')
  await editor.submit(true)
  assert.equal(JSON.parse(bodies[1]).revision, '2')
  assert.deepEqual(JSON.parse(bodies[1]).design, {})
  assert.equal(editor.getState().dirty, false)
  currentAppearance.receive(snapshot)
  assert.equal(currentAppearance.getState().project.palette, 'violet')
})

test('only a clean editor receives a newer revision before editing', () => {
  const editor = createProjectEditor(ocean)
  const project = { ...ocean, palette: 'graphite', revision: '10' } as const
  editor.receive(project)
  assert.deepEqual(editor.getState().draft, project)
  editor.set({ palette: 'mono' })
  editor.receive({ ...project, palette: 'violet', revision: '11' })
  assert.equal(editor.getState().draft.revision, '10')
  assert.equal(editor.getState().draft.palette, 'mono')
  editor.discard()
  assert.deepEqual(editor.getState().draft, project)
  assert.equal(editor.getState().dirty, false)
})

test('advanced preview colors are independent and invalid values never reach CSS', () => {
  const style = appearanceStyle({
    ...ocean,
    light: { accent: '#154DAA', link: '#0000FF', background: { fill: 'solid', start: '#120F20', end: '' } },
    dark: { accent: 'invalid', background: { fill: 'gradient', start: '#FFFFFF', end: '#000000' } },
  })
  assert.equal(style['--flint-custom-accent-light'], '#154DAA')
  assert.equal(style['--flint-custom-link-light'], '#0000FF')
  assert.equal(style['--flint-custom-accent-dark'], undefined)
  assert.equal(style['--flint-custom-hue-dark'], undefined)
  assert.equal(style['--flint-custom-image-light'], undefined)
  assert.equal(style['--flint-custom-page-ink-light'], '#fff')
  assert.match(style['--flint-custom-image-dark'], /20 24 32 \/ 84%/)
  assert.equal(style['--flint-custom-page-ink-dark'], undefined)
  assert.deepEqual(appearanceStyle(ocean), {})
})

test('page gradients keep their stops, soften extremes and leave quiet colors intact', () => {
  const mixed = { fill: 'gradient' as const, start: '#FF0000', end: '#0000FF' }
  const project = { ...ocean, ...mixed, light: { background: mixed }, dark: { background: mixed } }
  const style = appearanceStyle(project)
  assert.match(style['--flint-custom-image-light'], /255 255 255 \/ 91%/)
  assert.match(style['--flint-custom-image-dark'], /20 24 32 \/ 84%/)
  for (const mode of ['light', 'dark']) {
    assert.match(style[`--flint-custom-image-${mode}`], /135deg in srgb, #FF0000, #0000FF/)
    assert.equal(style[`--flint-custom-canvas-${mode}`], undefined)
    assert.equal(style[`--flint-custom-page-ink-${mode}`], undefined)
  }
  assert.equal(style['--flint-custom-fill'], primaryFillStyle(project)['--flint-custom-fill'])
  const quiet = appearanceStyle({
    ...ocean,
    light: { background: { fill: 'gradient', start: '#FAFAFA', end: '#E7E8ED' } },
    dark: { background: { fill: 'gradient', start: '#11151B', end: '#202630' } },
  })
  assert.equal(quiet['--flint-custom-image-light'], 'linear-gradient(135deg in srgb, #FAFAFA, #E7E8ED)')
  assert.equal(quiet['--flint-custom-image-dark'], 'linear-gradient(135deg in srgb, #11151B, #202630)')
})

test('background intensity is independent of the selected colors and the primary fill', () => {
  const solid = { fill: 'solid', start: '#000000', end: '' } as const
  assert.equal(backgroundIntensity(solid, 'light'), 100)
  assert.equal(selectBackground(ocean, 'light', 'solid').intensity, 12)
  const gradient = selectBackground(ocean, 'dark', 'gradient')
  assert.equal(gradient.intensity, 12)
  const project = { ...ocean, light: { background: { ...solid, intensity: 0 } }, dark: { background: gradient } }
  assert.equal(appearanceStyle(project)['--flint-custom-canvas-light'], '#FFFFFF')
  assert.equal(selectBackground(project, 'light', 'gradient').intensity, 0)
  const editor = createProjectEditor(project)
  editor.setMode('light', { background: { ...solid, intensity: 50 } })
  assert.equal(editor.getState().dirty, true)
  const style = appearanceStyle(editor.getState().draft)
  assert.equal(style['--flint-custom-canvas-light'], '#808080')
  assert.equal(style['--flint-custom-fill'], undefined)
  assert.equal(style['--flint-custom-image-dark'], appearanceStyle(project)['--flint-custom-image-dark'])
  editor.setMode('light', { background: { ...solid, intensity: 0 } })
  assert.equal(editor.getState().dirty, false)
  const invalid = appearanceStyle({ ...ocean, light: { background: { ...solid, intensity: 101 } } })
  assert.deepEqual(invalid, {})
})

test('full and partial gradient intensity preserve mixed stops under a contrast layer', () => {
  const full = { fill: 'gradient' as const, start: '#FFFFFF', end: '#000000', intensity: 100 }
  const style = appearanceStyle({
    ...ocean, light: { background: full }, dark: { background: { ...full, intensity: 90 } },
  })
  assert.equal(style['--flint-custom-image-light'], primaryFillStyle({ ...ocean, ...full })['--flint-custom-fill'])
  assert.match(style['--flint-custom-image-dark'], /0 0 0 .*20 24 32 \/ 10%.*#FFFFFF, #000000/)
  assert.equal(style['--flint-custom-page-ink-dark'], '#fff')
})

test('custom accent produces independent theme tones for light and dark', () => {
  const style = appearanceStyle({ ...ocean, light: { accent: '#888888' }, dark: { accent: '#FFFF00' } })
  assert.equal(style['--flint-custom-hue-light'], '0.00000')
  assert.equal(style['--flint-custom-chroma-light'], '0.00000')
  assert.equal(style['--flint-custom-hue-dark'], '60.00000')
  assert.equal(style['--flint-custom-chroma-dark'], '1.00000')
})

test('overrides reject incomplete HEX and resetting a mode yields a clean draft', async t => {
  const editor = createProjectEditor(ocean)
  const fetch = t.mock.method(globalThis, 'fetch')
  editor.setMode('light', { link: '#12' })
  assert.equal(editor.getState().invalidColors['light.link'], true)
  await editor.submit()
  assert.equal(fetch.mock.callCount(), 0)
  editor.setMode('light', { link: '' })
  editor.setMode('light', { background: selectBackground(ocean, 'light', 'gradient') })
  assert.equal(editor.getState().dirty, true)
  editor.setMode('light', { background: selectBackground(ocean, 'light', 'palette') })
  assert.equal(editor.getState().dirty, false)
})

test('uses a readable first stop without overwriting an explicit link color', () => {
  const project = { ...ocean, fill: 'gradient', start: '#0B00BC', end: '#111E4F',
    dark: { accent: '#FF7A05' } } as const
  const style = appearanceStyle(project)
  assert.equal(style['--flint-custom-link-light'], '#0B00BC')
  assert.notEqual(style['--flint-custom-link-dark'], '#0B00BC')
  assert.equal(style['--flint-custom-accent-shade-dark'], '#fff')
  const explicit = appearanceStyle({ ...project, dark: { ...project.dark, link: '#FAD195' } })
  assert.equal(explicit['--flint-custom-link-dark'], '#FAD195')
})

test('reapplying a saved preset is clean regardless of server field order', () => {
  const editor = createProjectEditor({
    ...ocean, palette: 'graphite', design: { font: 'system', radius: 'square', density: 'compact' },
  })
  const preset = presets.find(item => item.name === 'Compact graphite')
  assert.ok(preset)
  editor.set({ light: {}, dark: {}, ...preset.settings })
  assert.equal(editor.getState().dirty, false)
  editor.set({ design: { ...preset.settings.design, density: 'spacious' } })
  assert.equal(editor.getState().dirty, true)
  editor.set(preset.settings)
  assert.equal(editor.getState().dirty, false)
})

test('surface changes compare colors and effective intensity independently of key order', () => {
  const header = { fill: 'gradient' as const, start: '#AA11CC', end: '#111111', intensity: 10 }
  const editor = createProjectEditor({ ...ocean, design: { light: { header } } })
  editor.setSurface('light', 'header', { intensity: 10, fill: 'gradient', start: '#aa11cc', end: '#111111' })
  assert.equal(editor.getState().dirty, false)
  editor.setSurface('light', 'header', { ...header, intensity: 0 })
  assert.equal(editor.getState().dirty, true)
  editor.setSurface('light', 'header', header)
  editor.setSurface('dark', 'sidebar', header)
  assert.equal(editor.getState().dirty, true)
  editor.setSurface('dark', 'sidebar', selectBackground(ocean, 'dark', 'palette', 'sidebar'))
  assert.equal(editor.getState().dirty, false)
})

test('project surfaces preview independently with readable text and discard cleanly', () => {
  const original = currentAppearance.getState().project
  const editor = createProjectEditor(original)
  const white = { fill: 'solid' as const, start: '#FFFFFF', end: '', intensity: 100 }
  editor.setSurface('dark', 'sidebar', white)
  editor.setSurface('light', 'header', { fill: 'gradient', start: '#121212', end: '#070707', intensity: 100 })
  editor.set({ design: { ...editor.getState().draft.design, textSize: 'large', density: 'compact' } })
  const style = appearanceStyle(editor.getState().draft)
  assert.equal(style['--flint-sidebar-ink-dark'], '#000')
  assert.equal(style['--flint-header-ink-light'], '#fff')
  assert.match(style['--flint-header-light'], /linear-gradient/)
  assert.equal(style['--flint-project-size'], '16px')
  assert.equal(style['--flint-header-dark'], undefined)
  assert.equal(style['--flint-sidebar-light'], undefined)
  assert.equal(style['--flint-custom-image-light'], undefined)
  editor.setSurface('dark', 'sidebar', { ...white, fill: 'palette' })
  assert.equal(editor.getState().draft.design?.dark, undefined)
  assert.ok(editor.getState().draft.design?.light?.header)
  editor.discard()
  assert.deepEqual(editor.getState().draft, original)
})
