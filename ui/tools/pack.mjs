import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { copyFile, cp, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const config = JSON.parse(await readFile(join(root, 'package.json'), 'utf8'))
const output = join(root, 'sdk')
const temp = await mkdtemp(join(tmpdir(), 'flint-sdk-'))

try {
  await mkdir(output, { recursive: true })
  for (const client of ['react', 'vue']) {
    const stage = join(temp, client)
    await cp(join(root, 'src', client), join(stage, client), {
      recursive: true,
      filter: source => !source.endsWith('/entry.ts'),
    })
    await cp(join(root, 'src', 'shared'), join(stage, 'shared'), { recursive: true })
    await mkdir(join(stage, 'native'))
    await copyFile(join(root, 'src', 'native', 'session-history.js'), join(stage, 'native', 'session-history.js'))
    await cp(join(root, 'src', 'datagrid'), join(stage, 'datagrid'), {
      recursive: true,
      filter: source => !source.endsWith('/' + (client === 'react' ? 'vue' : 'react')),
    })
    await copyFile(join(root, 'tools', 'build.mjs'), join(stage, 'build.mjs'))
    await copyFile(join(root, 'tools', 'build.d.mts'), join(stage, 'build.d.mts'))

    const framework = client === 'react' ? ['react', 'react-dom'] : ['vue']
    const inertia = client === 'react' ? '@inertiajs/react' : '@inertiajs/vue3'
    const plugin = '@vitejs/plugin-' + client
    const peers = Object.fromEntries([...framework, inertia].map(name => [name, config.dependencies[name]]))
    const entry = `./${client}/index.${client === 'react' ? 'tsx' : 'ts'}`
    const gridEntry = client === 'react' ? './datagrid/react/DataGrid.tsx' : './datagrid/vue/index.ts'
    const fieldProps = client === 'react' ? 'ReactFieldProps' : 'VueFieldProps'
    const types = "export type { Field, FieldValue, SettingsSection, SettingItem, SettingComponentProps, ShellProps, SlotProps, " + fieldProps + " } from './shared/contracts.ts'\n"
    const clientPropTypes = client === 'react'
      ? 'AlertProps, AlertTone, BadgeProps, BadgeTone, BatchEditorProps, ButtonProps, DialogSurfaceProps, FileUploadProps, FormFieldProps, GalleryEditorProps, PageHeaderProps, PanelProps, ProfileFormProps, RichTextEditorProps, SectionEditorProps, TabsProps, TreePickerProps, '
      : 'TreePickerProps, '
    await writeFile(join(stage, 'index.d.ts'), types +
      "export type { RecordDetailProps } from './shared/recordDetail.ts'\n" +
      "export type { PageProps } from './shared/page.ts'\n" +
      "export type { CustomWidgetProps, Widget } from './shared/dashboard.ts'\n" +
      "export type { PanelRequestOptions } from './shared/panelRequest.ts'\n" +
      "export type { IconName } from './shared/icons.ts'\n" +
      "export type { FileFieldConfig } from './shared/fileField.ts'\n" +
      "export type { MediaProcessingStatus, UploadStatus } from './shared/tusUpload.ts'\n" +
      "export type { FileRemoval } from './shared/editor.ts'\n" +
      "export type { EditorValue, Values, Localized, PendingUpload, RichTextImageOption, RichTextUpload, SectionDescriptor, SectionResult, SectionState, BatchEditApplyResult, BatchEditChange, BatchEditColumn, BatchEditConflict, BatchEditDescriptor, BatchEditPreview, BatchEditPreviewRow, BatchEditRow, GalleryItem, GalleryState, GalleryUploadConfig, StagedGalleryUpload, ProfileField, ProfileFieldKind, ProfileFormDescriptor, ProfileFormField, ProfileFormSection, ProfileOption, ProfileSection, ProfileValue, ProfileValues } from './shared/contracts.ts'\n" +
      "export type { ProfileFormController, ProfileFormRequestFn, ProfileFormState, ResolvedProfileSection } from './shared/profileForm.ts'\n" +
      "export type { GalleryDraftItem, GalleryEditorController, GalleryEditorOptions, GalleryEditorState } from './shared/galleryEditor.ts'\n" +
      "export type { BatchEditRecordInput, BatchEditRefreshReason, BatchEditRowMeta, BatchEditorController, BatchEditorOptions, BatchEditorRequestFn, BatchEditorState } from './shared/batchEditor.ts'\n" +
      "export type { FormSurface, FormTab, FormGroup, FormLayout, When, GridView, NavigationBadge, ResourcePresentation } from './shared/contracts.ts'\n" +
      "export type { ActionDescriptor, ActionRefreshReason, RecordActionButtonProps } from './shared/actionButton.ts'\n" +
      "export type { ClassifiedWriteOutcome, FocusTarget, PendingWrite, WriteEngine, WritePayload, WritePhase, WriteReply, WriteRunOptions, WriteState, WriteStateOptions } from './shared/writeState.ts'\n" +
      "export { readGridWorkspace, saveGridWorkspace, type GridPreferences } from './shared/gridViews.ts'\n" +
      "export type { CommandApplyRequest, CommandConfirmation, CommandEditorOptions, CommandEditorState, CommandPreviewRequest } from './shared/commandEditor.ts'\n" +
      "export type { SectionRequest, SectionResponse, StandaloneSectionOptions, StandaloneSectionState } from './shared/sectionEditor.ts'\n" +
      "export type { Language, LocaleSpec } from './shared/locale.ts'\n" +
      "export type { TreeNode, TreePage, TreePickerController, TreePickerState, TreeSource, VisibleTreeRow } from './shared/treePicker.ts'\n" +
      `export { Alert, Badge, BatchEditor, Button, ChoicePicker, Drawer, FileUpload, FormField, GalleryEditor, HtmlEditor, Icon, Modal, PageHeader, Panel, ProfileForm, RecordActionButton, RichTextEditor, SectionEditor, Shell, Tabs, TreePicker, batchEditRowLabel, beginProgress, buildVisibleTreeRows, claimPendingWrite, classifyWriteReply, confirmAction, createBatchEditor, createCommandEditorState, createGalleryEditor, createProfileForm, createSectionEditorState, createTreePicker, createWriteState, defaultLocales, diffProfileValues, focusFirstInvalid, formatBatchValue, formatProfileValue, groupProfileFields, hasOverlappingWrite, mountFlint, normalizeLocaleTag, notify, panelRequest, pendingWritesSnapshot, refreshNavigationBadges, refreshNotificationCenter, registerMessages, restoreFocus, selectedTreeIds, subscribePendingWrites, useCommandEditor, useDraftGuard, useLocale, usePanelRequest, useSectionEditor, useWriteState } from '${entry}'\n` +
      `export type { ${clientPropTypes}PanelRequestResult, SectionFieldSpec, TabItem } from '${entry}'\n` +
      `export type { ChoicePickerProps, ChoiceSource, ChoiceValue, FieldChoice } from '${entry}'\n` +
      `export type { ConfirmationRequest, FeedbackOptions, FlintMountOptions, Notification } from '${entry}'\n`)

    const packageJSON = {
      name: '@assurrussa/flint-' + client,
      version: '0.2.0',
      type: 'module',
      sideEffects: ['**/*.css', './native/session-history.js'],
      types: './index.d.ts',
      exports: {
        '.': { types: './index.d.ts', import: entry },
        './datagrid': { types: gridEntry, import: gridEntry },
        './build': { types: './build.d.mts', import: './build.mjs' },
      },
      dependencies: Object.fromEntries(Object.entries(config.dependencies).filter(([name]) =>
        name === 'tus-js-client' || name.startsWith('@tiptap/'))),
      peerDependencies: { ...peers, [plugin]: config.devDependencies[plugin], vite: config.devDependencies.vite },
    }

    await writeFile(join(stage, 'package.json'), JSON.stringify(packageJSON, null, 2) + '\n')
    const result = execFileSync('npm', ['pack', '--json', '--ignore-scripts', '--cache', join(temp, 'npm-cache')], {
      cwd: stage,
      encoding: 'utf8',
    })
    const [{ filename }] = JSON.parse(result)
    const archive = join(stage, filename)
    await copyFile(archive, join(output, `flint-${client}.tgz`))

    const lockPath = join(root, 'scaffold', client, 'package-lock.json')
    const lock = JSON.parse(await readFile(lockPath, 'utf8'))
    const dependency = lock.packages['node_modules/' + packageJSON.name]
    const integrity = createHash('sha512').update(await readFile(archive)).digest('base64')
    dependency.version = packageJSON.version
    dependency.dependencies = packageJSON.dependencies
    dependency.integrity = 'sha512-' + integrity
    await writeFile(lockPath, JSON.stringify(lock, null, 2) + '\n')
  }
} finally {
  await rm(temp, { recursive: true, force: true })
}
