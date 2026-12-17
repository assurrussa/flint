import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import ts from 'typescript'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))

const expectedExports = [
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
  'createCommandEditorState',
  'useCommandEditor',
  'useDraftGuard',
  'useLocale',
  'usePanelRequest',
  'useSectionEditor',
  'useWriteState',
  'createProfileForm',
  'createWriteState',
  'createSectionEditorState',
  'restoreFocus',
  'focusFirstInvalid',
  'claimPendingWrite',
  'hasOverlappingWrite',
]

for (const client of ['react', 'vue']) {
  test(`${client} public SDK retains the v2 components and form types`, () => {
    const path = `${root}/src/${client}/index.${client === 'react' ? 'tsx' : 'ts'}`
    const source = ts.createSourceFile(path, readFileSync(path, 'utf8'), ts.ScriptTarget.Latest)
    const names = new Set(source.statements.flatMap(statement =>
      ts.isExportDeclaration(statement) && statement.exportClause && ts.isNamedExports(statement.exportClause)
        ? statement.exportClause.elements.map(element => element.name.text)
        : [],
    ))
    for (const name of [...expectedExports, 'FormGroup', 'FormLayout', 'When', 'GridView', 'ProfilePageProps']) {
      assert.ok(names.has(name), `Missing ${name}`)
    }
  })
}
