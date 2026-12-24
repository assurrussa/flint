import type { TextOptions } from '../form/length.ts'

import type { Appearance } from './appearance.ts'
import type { Language, LocaleSpec, Parameters } from './locale.ts'
import type { Notification } from './feedback.ts'

import type { GridImageDisplay, GridPagerData, GridSort, GridSummaryItem } from '../datagrid/contract.ts'

export type RowAction = 'view' | 'edit' | 'restore' | 'delete' | 'forceDelete'

export type JSONPrimitive = string | number | boolean | null
export type JSONValue = JSONPrimitive | { [key: string]: JSONValue } | JSONValue[]
export type FieldValue = JSONValue
export type EditorValue = FieldValue | string[]
export type Values = Record<string, EditorValue>
export type Localized = Partial<Record<Language, string>>

export interface Field extends TextOptions {
  translationInput?: { locale: string; source: string; sourceLocale: string; fallback?: string; fallbackLocale?: string }
  translationHint?: string
  rating?: { stars: number, once?: boolean, confirm?: boolean }
  slug?: { sources: string[], unicode?: boolean, prefix?: string }
  precognitive?: boolean
  key: string
  currency?: string
  badges?: Record<string, { label: string; tooltip?: string; labels?: Localized; tone: 'neutral' | 'info' | 'warning' | 'success' | 'danger' }>
  label: string
  labels?: Localized
  kind: 'text' | 'textarea' | 'html' | 'richtext' | 'boolean' | 'integer'
    | 'date' | 'datetime' | 'decimal' | 'float' | 'json' | 'keyvalue' | 'color'
    | 'markdown' | 'code' | 'json_repeater' | 'tags' | 'select' | 'multiselect'
    | 'action_file' | 'morph_to' | string
  colSpan?: number
  summaries?: string[]
  actionFile?: { maxBytes?: number; mediaTypes?: string[] }
  morphTargets?: { type: string; label: string; labels?: Localized }[]
  read: boolean
  hideOnIndex?: boolean
  hideOnDetail?: boolean
  externalLink?: boolean
  create: boolean
  update: boolean
  nullable: boolean
  required: boolean
  filter: boolean
  relationMany?: boolean
  pivotFields?: Field[]
  quickCreate?: QuickCreateConfig
  choiceMode?: 'local' | 'list'
  minItems?: number
  maxItems?: number
  sortable?: boolean
  component?: string
  displayComponent?: string
  indexComponent?: string
  tree?: { leafOnly?: boolean }
  gallery?: { minItems?: number, maxItems?: number, allowCover?: boolean }
  keyValue?: { keyLabel?: string, valueLabel?: string, keyPlaceholder?: string, valuePlaceholder?: string, maxPairs?: number, maxKeyLength?: number, maxValueLength?: number }
  code?: { language?: string, lineNumbers?: boolean, rows?: number }
  jsonRepeater?: { fields: Field[], choices?: Record<string, FieldChoice[]>, minItems?: number, maxItems?: number, reorderable?: boolean, addLabel?: string }
  tags?: { maxItems?: number, maxTagLength?: number, suggestions?: string[] }
  richTextPreset?: 'compact' | 'article'
  display?: GridImageDisplay
  upload?: { mode: 'multipart' | 'tus', preview?: 'image' | 'audio' | 'video' | 'media', mediaTypes: string[], maxBytes: number,
    processingMode?: 'manual' | 'automatic' }
}

export interface QuickCreateConfig {
  resource: string
  fields?: string[]
}

export interface QuickCreateForm {
  resource: string
  title: string
  titles?: Localized
  submitUrl: string
  fields: Field[]
  choices?: Record<string, FieldChoice[]>
  initialValues?: Values
}

export type PivotMap = Record<string, Record<string, Record<string, FieldValue>>>

export interface Filter {
  tooltip?: string
  key: string
  label: string
  labels?: Localized
  kind: string
  inputType?: string
  defaultChecked?: boolean
  choices?: FieldChoice[]
}

export interface FormGroup {
  tooltip?: string
  inline?: boolean
  key?: string
  saveIndependently?: boolean
  title: string
  titles?: Localized
  fields: string[]
  columns?: number
  collapsible?: boolean
  collapsed?: boolean
}

export interface FormLayout {
  columns?: number
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  tabs?: FormTab[]
}

export interface When {
  field?: string
  op?: 'eq' | 'neq' | 'in' | 'not_in' | 'empty' | 'not_empty'
  equals?: string
  values?: string[]
  all?: When[]
  any?: When[]
}

export type FieldRules = { visibleWhen?: When, editableWhen?: When, requiredWhen?: When }

export interface FormTab {
  tooltip?: string
  sections?: FormGroup[]
  key: string
  title: string
  titles?: Localized
  fields: string[]
}

export type FormSurface = 'page' | 'modal' | 'drawer'
export interface GridView {
  id: string
  name: string
  names?: Localized
  layout?: import('../datagrid/contract.ts').GridLayout
  filters?: Record<string, string>
  sort?: string
  pageSize?: number
}

export interface ResourcePresentation {
  tooltip?: string
  rowActionTooltips?: Partial<Record<RowAction, string>>
  lazyDetail?: boolean
  viewLayout?: FormLayout
  createLayout?: FormLayout
  editLayout?: FormLayout
  rules?: Record<string, FieldRules>
  grid?: {
    summaryFields?: string[]
    filterLinks?: { key: string, values: string[], labels?: Record<string, Localized> }
    layout?: import('../datagrid/contract.ts').GridLayout
    views?: GridView[]
    emptyState?: { text: string, translations?: Localized }
  }
  view?: 'modal' | 'drawer'
  create?: FormSurface
  edit?: FormSurface
  tabs?: FormTab[]
  titleField?: string
  previewField?: string
}

export interface Resource {
  key: string
  presentation?: ResourcePresentation
  title: string
  titles?: Localized
  url: string
  fields: Field[]
  filters?: Filter[]
  canCreate: boolean
  compactActions?: boolean
  overflowActions?: RowAction[]
  softDelete?: boolean
  forceDelete?: boolean
  versioned?: boolean
}

export interface NavigationLink {
  tooltip?: string
  id?: string
  icon?: string
  title: string
  titles?: Localized
  url: string
  active?: boolean
  parent?: string
}

export interface NavigationGroup {
  tooltip?: string
  id: string
  title: string
  titles?: Localized
}

export interface NavigationBadge {
  tooltip?: string
  icon?: string
  count?: number
  text?: string
  texts?: Localized
  tone?: 'neutral' | 'primary' | 'success' | 'warning' | 'danger'
}

export interface Breadcrumb {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  onSuccess?: (page: any) => void
  title: string
  titles?: Localized
  url?: string
}

export interface Brand {
  name: string
  logoUrl?: string
  logoLightUrl?: string
  logoDarkUrl?: string
  editUrl?: string
  revision?: string
}

export interface Profile {
  name: string
  email: string
  roles?: { name: string, scope?: string }[]
  role?: string
  avatarUrl?: string
  profileUrl: string
  editUrl?: string
  accountUrl?: string
  settingsUrl?: string
  logoutUrl?: string
  securityUrl?: string
}

export type ProfileFieldKind = 'text' | 'textarea' | 'select' | 'boolean' | 'date'

export interface ProfileOption {
  value: string
  label: string
  labels?: Localized
}

export interface ProfileField {
  key: string
  kind?: ProfileFieldKind
  label: string
  labels?: Localized
  options?: ProfileOption[]
  required?: boolean
  placeholder?: string
  placeholders?: Localized
  help?: string
  helps?: Localized
  rows?: number
}

export interface ProfileSection {
  key: string
  title: string
  titles?: Localized
  description?: string
  descriptions?: Localized
  fields: ProfileField[]
}

export type ProfileValue = string | boolean | null
export type ProfileValues = Record<string, ProfileValue>

export interface ProfileFormField extends ProfileField {
  value: ProfileValue
  error?: string
}

export interface ProfileFormSection {
  key: string
  title: string
  titles?: Localized
  description?: string
  descriptions?: Localized
  fields: ProfileFormField[]
}

export interface ProfileFormDescriptor {
  url: string
  patchUrl?: string
  fields: ProfileFormField[]
  sections?: ProfileFormSection[]
}

export interface ProfilePageProps extends ShellProps {
  profileForm?: ProfileFormDescriptor
}

export type SettingsSection = 'interface' | 'appearance'

export interface SettingItem {
  id: string
  group: SettingsSection | 'security'
  project?: boolean
  settingsPage?: boolean
  title: string
  titles?: Localized
  component?: string
  url?: string
  inertia?: boolean
}

export interface ShellProps {
  assistant?: import('./assistant.ts').Assistant
  headerLinks?: { tooltip?: string, id: string, label: string, labels?: Record<string, string>, icon?: string, count?: number, url: string }[]
  notificationCenter?: import('./inbox.ts').NotificationCenter
  operationCenter?: import('./operations.ts').OperationCenter
  recordNavigation?: { url: string, resources: string[], badgeSeconds: number }
  workspace?: {
    url: string
    scope?: string
    dashboardWidths?: boolean
    entries: Record<string, { revision: string, value?: unknown }>
  }
  navigation?: NavigationLink[]
  navigationGroups?: NavigationGroup[]
  navigationBadges?: Record<string, NavigationBadge>
  searchItems?: NavigationLink[]
  breadcrumbs?: Breadcrumb[]
  homeUrl?: string
  appearance?: Appearance
  icons?: Record<string, import('./icons.ts').IconDefinition>
  rolePreviewUrl?: string
  dashboardUrl?: string
  layoutNotice?: { text: string, linkUrl: string, linkLabel: string }
  profile?: Profile
  brand?: Brand
  locale?: Language
  localeRevision?: string
  locales?: LocaleSpec[]
  localeMessages?: Record<string, string>
  feedbackMessages?: Record<string, Notification>
  localeUrl?: string
  themeUrl?: string
  activeUrl?: string
  flintVersion?: string
  flintDevelopment?: { revision: string; branch?: string; modified?: boolean }
  slots?: Record<string, { id: string, target?: string }[]>
  slotProps?: Record<string, unknown>
  settingsItems?: SettingItem[]
  settingsFormActions?: string[]
  settingsSection?: SettingsSection
}

export interface InfoProps extends ShellProps {
  info: { title: string, titles?: Localized, body: string, back?: NavigationLink }
}

export interface SlotProps<T = Record<string, unknown>> extends ShellProps {
  data?: T
  active?: string
  sidebarCollapsed?: boolean
  onNavigate?: (event: MouseEvent) => void
  operationsSummary?: import('./operations.ts').OperationCenter
  resource?: Resource
  record?: RecordData | ListRecord
  mode?: 'create' | 'edit'
}

export interface SettingComponentProps<T = Record<string, unknown>> extends SlotProps<T> {
  setting: SettingItem
}

export interface RecordData {
  lockedRatings?: Record<string, boolean>
  id: string
  revision?: string
  snapshot?: string
  values: Values
  pivot?: Record<string, FieldValue>
  pivotValues?: PivotMap
  repeaterUrl?: string
  repeaters?: Record<string, RepeaterRow[]>
}

export interface ListRecord extends RecordData {
  viewUrl?: string
  detailUrl?: string
  exportContext?: string
  relationsUrl?: string
  historyUrl?: string
  historyViewUrl?: string
  detachUrl?: string
  pivotUrl?: string
  canAttach?: boolean
  inlineValues?: Record<string, FieldValue>
  inlineUrl?: string
  duplicateUrl?: string
  rowActions?: BulkUpdateAction[]
  recordActions?: { key: string; url: string; disabled?: string; disabledLabels?: Localized; description?: RecordAction }[]
  values: Record<string, FieldValue>
  richTextDocs?: Record<string, string>
  fieldTooltips?: Record<string, string>
  fieldLinks?: Record<string, string>
  fileInfo?: Record<string, { mime?: string, preview?: 'image' | 'video', size?: number }>
  editUrl?: string
  deleteUrl?: string
  restoreUrl?: string
  forceDeleteUrl?: string
  trashed?: boolean
}

export interface ActionDownload {
  filename: string
  contentType?: string
  url?: string
  dataBase64?: string
}

export interface ActionEffect {
  notice?: string
  tone?: 'success' | 'info' | 'warning' | 'error'
  redirectUrl?: string
  operationId?: string
  download?: ActionDownload
}

export interface BulkUpdateAction {
  tooltip?: string
  url: string
  label: string
  labels?: Localized
}

export interface RecordAction {
  tooltip?: string
  key: string
  primary?: boolean
  label: string
  labels?: Localized
  icon?: string
  danger?: boolean
  confirm?: string
  confirmLabels?: Localized
  sideEffectOnly?: boolean
  bulk?: boolean
  bulkUrl?: string
  form?: {
    fields: Field[]
    rules?: Record<string, FieldRules>
    initialValues?: Values
    choices?: Record<string, FieldChoice[]>
    choiceSearch?: string[]
    choicesUrl?: string
  }
}

export interface BatchEditColumn {
  key: string
  label: string
  labels?: Localized
  kind: 'text' | 'integer' | 'boolean' | 'select' | 'date' | 'decimal' | string
  currency?: string
  required?: boolean
  nullable?: boolean
  choices?: FieldChoice[]
}

export interface BatchEditRow {
  id: string
  revision: string
  values: Record<string, FieldValue>
}

export interface BatchEditDescriptor {
  columns: BatchEditColumn[]
  rows: Record<string, BatchEditRow>
  previewUrl: string
  applyUrl: string
}

export interface BatchEditChange {
  from: FieldValue
  to: FieldValue
}

export interface BatchEditPreviewRow {
  id: string
  revision: string
  changes: Record<string, BatchEditChange>
}

export interface BatchEditPreview {
  rows: BatchEditPreviewRow[]
  unchangedCount?: number
  confirmation?: string
}

export interface BatchEditConflict {
  id: string
  revision: string
  values: Record<string, FieldValue>
}

export interface BatchEditApplyResult {
  updated: number
  revisions?: Record<string, string>
  notification?: unknown
}

export interface ListProps extends ShellProps {
  openRecord?: ListRecord
  batchEdit?: BatchEditDescriptor
  inlineChoices?: Record<string, FieldChoice[]>
  formQuery?: string
  detailAttachments?: boolean
  titleAction?: { tooltip?: string; url?: string; label: string; labels?: Localized }
  resource: Resource
  rows?: ListRecord[]
  filters?: Record<string, string>
  sort?: GridSort
  page: number
  pageSize: number
  total: number
  gridPager?: GridPagerData
  exportUrl?: string
  exportQueueUrl?: string
  exportFormats?: string[]
  exportFields?: string[]
  exportMaxSelected?: number
  exportContext?: string
  importPreviewUrl?: string
  importQueueUrl?: string
  importApplyUrl?: string
  importFormats?: string[]
  importMaxBytes?: number
  bulkTrashUrl?: string
  bulkRestoreUrl?: string
  bulkForceDeleteUrl?: string
  bulkUpdates?: BulkUpdateAction[]
  recordActions?: RecordAction[]
  summaries?: Record<string, GridSummaryItem[]>
  gridAutoLoad?: boolean
  gridScroll?: { data: ListRecord[] }
}

export interface FieldChoice {
  value: string
  label: string
  labels?: Localized
  disabled?: boolean
}

export interface TusLive {
  key: string
  channel: string
  authUrl: string
  clientUrl: string
}

export interface PendingUpload {
  receipt: string
  name: string
  expiresAt: string
}

export interface TusClient {
  endpoint: string
  chunkSize: number
  metadata?: Record<string, string>
  statusUrl: string
  live?: TusLive
  processingMetadata?: Record<string, string>
  processingResumeMetadata?: Record<string, string>
  processingRequired?: boolean
  processingStatus?: boolean
  pending?: PendingUpload
}

export interface RichTextImageOption {
  id: string
  label: string
  url: string
  kind?: 'video'
  processing?: 'pending' | 'ready' | 'failed' | 'unavailable'
  variant?: 'primary' | 'compressed'
  managed?: boolean
  retryUrl?: string
}

export interface RichTextUpload {
  video?: TusClient & { confirmUrl: string, maxBytes: number }
  createUrl: string
  choicesUrl: string
  fileField: string
  values: Record<string, string>
  idPrefix: string
  imageTypes?: string[]
  videoTypes?: string[]
}

export interface ReactiveField {
  key: string
  searchable?: boolean
  computed?: boolean
}

export interface ReactiveValues {
  choices?: Record<string, FieldChoice[]>
  computed?: Values
  invalid?: Record<string, string>
  disabled?: string[]
}

export interface RepeaterRow extends ReactiveValues {
  id?: string
  revision?: string
  values: Values
}

export interface Repeater {
  key: string
  label: string
  labels?: Localized
  fields: Field[]
  reactive?: ReactiveField[]
  initialValues?: Values
  min: number
  max: number
  reorderable?: boolean
  rules?: Record<string, FieldRules>
}

export interface FormPreview extends ReactiveValues {
  slugSuggestions?: Record<string, Record<string, string>>
  rows?: Record<string, RepeaterRow[]>
}

export interface ReactiveForm {
  url: string
  dependencies?: string[]
  fields?: ReactiveField[]
  repeaters?: Repeater[]
  initial: FormPreview
}

export interface SectionDescriptor {
  tooltip?: string
  relations?: Record<string, string[]>
  lockedRatings?: Record<string, boolean>
  relationChoices?: Record<string, FieldChoice[]>
  key: string
  /** Stable record identity when multiple records share the same section URL. */
  targetKey?: string
  saveUrl: string
  snapshot: string
  values: Values
}

/** An independent section returned by flint.EditSections, ready for SectionEditor. */
export interface SectionForm extends SectionDescriptor {
  inline?: boolean
  title?: string
  titles?: Localized
  searchUrl?: string
  targetKey: string
  fields: Field[]
  choices?: Record<string, FieldChoice[]>
}

export interface SectionState {
  sections: Record<string, SectionDescriptor>
  remainderSnapshot: string
  revision?: string
  snapshot?: string
}

export interface SectionResult extends FailureDetails {
  key?: string
  changed?: boolean
  sectionState?: SectionState
  code?: string
  message?: string
  errors?: Record<string, string>
  errorCodes?: Record<string, string>
  errorParams?: Record<string, Parameters>
}

export interface GalleryItem {
  id: string
  revision: string
  label: string
  mime?: string
  kind: 'image' | 'video' | 'file'
  position: number
  cover?: boolean
  previewUrl: string
  downloadUrl?: string
}

export interface GalleryUploadConfig {
  tus?: Omit<TusClient, 'statusUrl'>
  mode: 'multipart' | 'tus'
  mediaTypes: string[]
  maxBytes: number
}

export interface GalleryState {
  field: string
  revision: string
  items: GalleryItem[]
  upload?: GalleryUploadConfig
  minItems?: number
  maxItems?: number
  allowCover?: boolean
  canUpload?: boolean
  canSave?: boolean
  canDelete?: boolean
  loadUrl?: string
  uploadUrl?: string
  saveUrl?: string
}

export interface StagedGalleryUpload {
  receipt: string
  label: string
  mime: string
  kind: 'image' | 'video' | 'file'
  size: number
}

export interface FormProps extends ShellProps {
  wizard?: { checkUrl: string, optional?: string[], draftUrl?: string, draftFields?: string[] }
  galleries?: Record<string, GalleryState>
  sectionState?: SectionState
  reactive?: ReactiveForm
  relationsUrl?: string
  hasRelations?: boolean
  backUrl?: string
  initialValues?: Values
  formLinks?: Array<NavigationLink & { newTab?: boolean }>
  richTextImages?: Record<string, RichTextImageOption[]>
  richTextVideoChoices?: Record<string, string>
  richTextUploads?: Record<string, RichTextUpload>
  tusUploads?: Record<string, TusClient>
  fileProcessing?: Record<string, { statusUrl: string, retryUrl?: string }>
  nativeForms?: boolean
  resource: Resource
  mode: 'create' | 'edit'
  choices?: Record<string, FieldChoice[]>
  choiceSearchUrls?: Record<string, string>
  tagCreation?: Record<string, import('./choiceSearch.ts').TagCreation>
  treeChoiceUrls?: Record<string, string>
  quickCreateForms?: Record<string, QuickCreateForm>
  record?: RecordData
  submitUrl?: string
  deleteUrl?: string
}

export interface DiagnosticDetails {
  operation: string
  code: string
  reason: string
}

export interface FailureDetails {
  requestId?: string
  diagnostic?: DiagnosticDetails
}

export interface ErrorProps extends ShellProps {
  status?: number
  error?: { status?: number, message?: string, requestId?: string, loginUrl?: string, retryUrl?: string }
  code?: string
  errorCode?: string
  resetUrl?: string
}

export interface FieldProps {
  id: string
  field: Field
  choices?: readonly FieldChoice[]
  record?: Values
  mode?: 'form'
  disabled: boolean
  invalid?: boolean
  errorId?: string
}

export interface ReactFieldProps extends FieldProps {
  value: FieldValue
  onChange: (value: FieldValue) => void
}

export interface VueFieldProps extends FieldProps {
  modelValue: FieldValue
}
