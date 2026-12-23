import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))

const expectedRootExports = [
  'readGridWorkspace',
  'saveGridWorkspace',
  'Alert',
  'Badge',
  'Button',
  'ChoicePicker',
  'Drawer',
  'FileUpload',
  'FormField',
  'GalleryEditor',
  'HtmlEditor',
  'Icon',
  'Modal',
  'PageHeader',
  'Panel',
  'ProfileForm',
  'RecordActionButton',
  'RichTextEditor',
  'SectionEditor',
  'Shell',
  'Tabs',
  'TreePicker',
  'useCommandEditor',
  'useDraftGuard',
  'useLocale',
  'usePanelRequest',
  'useSectionEditor',
  'useWriteState',
  'FormGroup',
  'FormLayout',
  'When',
  'GridView',
  'ProfilePageProps',
  'WriteStateOptions',
  'SectionRequest',
  'CommandEditorOptions',
  'TreeNode',
  'GalleryEditorOptions',
  'BatchEditorRequestFn',
]

const controllerValues = [
  'createWriteState',
  'createSectionEditorState',
  'createCommandEditorState',
  'createBatchEditor',
  'createGalleryEditor',
  'createProfileForm',
  'createTreePicker',
  'claimPendingWrite',
  'classifyWriteReply',
  'hasOverlappingWrite',
  'pendingWritesSnapshot',
  'subscribePendingWrites',
  'focusFirstInvalid',
  'restoreFocus',
  'batchEditRowLabel',
  'formatBatchValue',
  'diffProfileValues',
  'formatProfileValue',
  'groupProfileFields',
  'buildVisibleTreeRows',
  'selectedTreeIds',
]

const controllerTypes = [
  'TreePickerController',
  'TreePickerState',
  'VisibleTreeRow',
  'GalleryEditorController',
  'GalleryEditorState',
  'GalleryDraftItem',
  'ProfileFormController',
  'ProfileFormState',
  'ProfileFormRequestFn',
  'ResolvedProfileSection',
  'BatchEditorController',
  'BatchEditorOptions',
  'BatchEditorState',
  'WriteEngine',
  'ClassifiedWriteOutcome',
  'PendingWrite',
  'FocusTarget',
]

const excludedFromRoot = [
  ...controllerValues,
  ...controllerTypes,
  'computeChartGeometry',
  'defaultChartValueFormat',
  'ChartGeometry',
]

function namedExportNames(path: string) {
  const source = ts.createSourceFile(path, readFileSync(path, 'utf8'), ts.ScriptTarget.Latest)
  return new Set(source.statements.flatMap(statement =>
    ts.isExportDeclaration(statement) && statement.exportClause && ts.isNamedExports(statement.exportClause)
      ? statement.exportClause.elements.map(element => element.name.text)
      : [],
  ))
}

for (const client of ['react', 'vue']) {
  test(`${client} public SDK retains root v2 exports and moves controllers to ./controllers`, () => {
    const rootPath = `${root}/src/${client}/index.${client === 'react' ? 'tsx' : 'ts'}`
    const rootNames = namedExportNames(rootPath)
    assert.equal(rootNames.size, 212, `Expected 212 root exports for ${client}, got ${rootNames.size}`)
    for (const name of expectedRootExports) {
      assert.ok(rootNames.has(name), `Missing root export ${name}`)
    }
    for (const name of excludedFromRoot) {
      assert.ok(!rootNames.has(name), `Unexpected root export ${name}; should not be on root .`)
    }

    const controllersPath = `${root}/src/${client}/controllers.ts`
    const controllerNames = namedExportNames(controllersPath)
    for (const name of [...controllerValues, ...controllerTypes]) {
      assert.ok(controllerNames.has(name), `Missing ./controllers export ${name}`)
    }
  })
}
