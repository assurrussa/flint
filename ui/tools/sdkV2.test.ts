import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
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

test('React, Vue, and pack.mjs declare full UI-SDK v2 export parity', () => {
  const reactIndex = readFileSync(root + '/src/react/index.tsx', 'utf8')
  const vueIndex = readFileSync(root + '/src/vue/index.ts', 'utf8')
  const packScript = readFileSync(root + '/tools/pack.mjs', 'utf8')

  for (const symbol of expectedExports) {
    assert.match(reactIndex, new RegExp(`\\b${symbol}\\b`), `React SDK missing ${symbol}`)
    assert.match(vueIndex, new RegExp(`\\b${symbol}\\b`), `Vue SDK missing ${symbol}`)
    assert.match(packScript, new RegExp(`\\b${symbol}\\b`), `pack.mjs index.d.ts missing ${symbol}`)
  }
})
