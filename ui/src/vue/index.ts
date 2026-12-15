import { createInertiaApp, router } from '@inertiajs/vue3'
import { createApp, h } from 'vue'
import type { DefineComponent } from 'vue'
import registry, { automaticPages } from 'virtual:flint-pages'

import '../shared/style.css'
import '../shared/feedback.css'
import type { ShellProps } from '../shared/contracts.ts'
import { installFeedback, notifyServer, type FlintMountOptions } from '../shared/feedback.ts'
import { currentLocale, translate } from '../shared/locale.ts'
import { installSettingsNavigation } from '../shared/settingsDraft.ts'
import { initializeGuestDocument } from '../shared/guest.ts'
import { installNavigationBadges } from '../shared/navigationBadges.ts'
import { customPage } from './CustomPage.ts'

export { default as HtmlEditor } from './HtmlEditor.vue'
export { default as ChoicePicker } from './ChoicePicker.vue'
export { default as RecordActionButton } from './RecordActionButton.vue'
export {
  Alert, Badge, Button, Drawer, FileUpload, FormField, Icon, Modal, PageHeader, Panel, RichTextEditor, SectionEditor, Tabs,
  type SectionFieldSpec, type TabItem,
} from './primitives.ts'
export { useLocale, usePanelRequest, useSectionEditor, useWriteState, type PanelRequestResult } from './composables.ts'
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

export type { Field, FieldValue, SettingComponentProps, SettingItem, SettingsSection, VueFieldProps, ShellProps, SlotProps } from '../shared/contracts.ts'
export { beginProgress, confirmAction, notify } from '../shared/feedback.ts'
export type { RecordDetailProps } from '../shared/recordDetail.ts'
export type { ConfirmationRequest, FeedbackOptions, FlintMountOptions, Notification } from '../shared/feedback.ts'
export { default as Shell } from './Shell.vue'

for (const name of automaticPages) registry[name] = customPage(registry[name] as DefineComponent)
const pages = registry as Record<string, DefineComponent>

export function mountFlint(options: FlintMountOptions = {}) {
  initializeGuestDocument()
  return createInertiaApp({
    progress: false,
    resolve(name) {
      if (!Object.hasOwn(pages, name)) throw new Error(`Unknown Flint page: ${name}`)
      return pages[name]!
    },
    setup({ el, App, props, plugin }) {
      if (props.initialPage.component !== 'Flint/Guest') {
        if (props.initialPage.props.navigationBadges) installNavigationBadges(router)
        currentLocale.initialize(router, props.initialPage.props as ShellProps)
        installFeedback(router, message => translate(currentLocale.getState().language, message), options.feedback)
        notifyServer(props.initialPage.flash?.notification)
        installSettingsNavigation(router, props.initialPage.props)
      }
      createApp({ render: () => h(App, props) }).use(plugin).mount(el)
    },
  })
}
