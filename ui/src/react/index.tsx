import { createInertiaApp, router } from '@inertiajs/react'
import type { ComponentType } from 'react'
import { createRoot } from 'react-dom/client'
import registry, { automaticPages } from 'virtual:flint-pages'

import '../shared/style.css'
import '../shared/feedback.css'
import type { ShellProps } from '../shared/contracts.ts'
import { installFeedback, notifyServer, type FlintMountOptions } from '../shared/feedback.ts'
import { currentLocale, translate } from '../shared/locale.ts'
import { installSettingsNavigation } from '../shared/settingsDraft.ts'
import { initializeGuestDocument } from '../shared/guest.ts'
import { installNavigationBadges } from '../shared/navigationBadges.ts'
import { customPage } from './CustomPage.tsx'
import type { PageProps } from '../shared/page.ts'

export { HtmlEditor } from './HtmlEditor.tsx'
export { ChoicePicker } from './ChoicePicker.tsx'
export { RecordActionButton } from './RecordActionButton.tsx'
export { Icon } from './Icon.tsx'
export {
  Alert, Badge, Button, Drawer, FileUpload, FormField, Modal, PageHeader, Panel, RichTextEditor, SectionEditor, Tabs,
  type AlertProps, type AlertTone, type BadgeProps, type BadgeTone, type ButtonProps, type DialogSurfaceProps,
  type FileUploadProps, type FormFieldProps, type PageHeaderProps, type PanelProps, type RichTextEditorProps,
  type SectionEditorProps, type SectionFieldSpec, type TabItem, type TabsProps,
} from './primitives.tsx'
export { useLocale, usePanelRequest, useSectionEditor, useWriteState, type PanelRequestResult } from './hooks.ts'
export {
  claimPendingWrite, classifyWriteReply, createWriteState, focusFirstInvalid, hasOverlappingWrite,
  pendingWritesSnapshot, restoreFocus, subscribePendingWrites,
  type ClassifiedWriteOutcome, type FocusTarget, type PendingWrite, type WriteEngine, type WritePayload,
  type WritePhase, type WriteReply, type WriteRunOptions, type WriteState, type WriteStateOptions,
} from '../shared/writeState.ts'
export {
  createSectionEditorState, type StandaloneSectionOptions, type StandaloneSectionState,
} from '../shared/sectionEditor.ts'
export type { IconName } from '../shared/icons.ts'
export type { FileFieldConfig } from '../shared/fileField.ts'
export type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
export type { FileRemoval } from '../shared/editor.ts'
export type { ActionDescriptor, ActionRefreshReason, RecordActionButtonProps } from '../shared/actionButton.ts'
export type { ChoicePickerProps, ChoiceSource, ChoiceValue } from '../shared/choiceSearch.ts'
export type {
  FieldChoice, Localized, PendingUpload, RichTextImageOption, RichTextUpload, SectionDescriptor, SectionResult, SectionState,
} from '../shared/contracts.ts'
export { refreshNavigationBadges } from '../shared/navigationBadges.ts'
export { refreshNotificationCenter } from '../shared/inbox.ts'
export { panelRequest, type PanelRequestOptions } from '../shared/panelRequest.ts'
export type { PageProps } from '../shared/page.ts'
export type { CustomWidgetProps, Widget } from '../shared/dashboard.ts'
export type { FormSurface, FormTab, NavigationBadge, ProfilePageProps, ResourcePresentation } from '../shared/contracts.ts'

export type { Field, FieldValue, ReactFieldProps, SettingComponentProps, SettingItem, SettingsSection, ShellProps, SlotProps } from '../shared/contracts.ts'
export { beginProgress, confirmAction, notify } from '../shared/feedback.ts'
export type { RecordDetailProps } from '../shared/recordDetail.ts'
export type { ConfirmationRequest, FeedbackOptions, FlintMountOptions, Notification } from '../shared/feedback.ts'
export { Shell } from './Shell.tsx'

for (const name of automaticPages) registry[name] = customPage(registry[name] as ComponentType<PageProps<unknown>>)
const pages = registry as Record<string, ComponentType>

export function mountFlint(options: FlintMountOptions = {}) {
  initializeGuestDocument()
  return createInertiaApp({
    progress: false,
    resolve(name) {
      if (!Object.hasOwn(pages, name)) throw new Error(`Unknown Flint page: ${name}`)
      return pages[name]!
    },
    setup({ el, App, props }) {
      if (props.initialPage.component !== 'Flint/Guest') {
        if (props.initialPage.props.navigationBadges) installNavigationBadges(router)
        currentLocale.initialize(router, props.initialPage.props as ShellProps)
        installFeedback(router, message => translate(currentLocale.getState().language, message), options.feedback)
        notifyServer(props.initialPage.flash?.notification)
        installSettingsNavigation(router, props.initialPage.props)
      }
      createRoot(el).render(<App {...props} />)
    },
  })
}
