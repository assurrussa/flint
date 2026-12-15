import { createInertiaApp, router } from '@inertiajs/react'
import type { ComponentType } from 'react'
import { createRoot } from 'react-dom/client'
import registry from 'virtual:flint-pages'

import '../shared/style.css'
import '../shared/feedback.css'
import type { ShellProps } from '../shared/contracts.ts'
import { installFeedback, notifyServer, type FlintMountOptions } from '../shared/feedback.ts'
import { currentLocale, translate } from '../shared/locale.ts'
import { installSettingsNavigation } from '../shared/settingsDraft.ts'
import { initializeGuestDocument } from '../shared/guest.ts'
import { installNavigationBadges } from '../shared/navigationBadges.ts'

export { HtmlEditor } from './HtmlEditor.tsx'
export { ChoicePicker } from './ChoicePicker.tsx'
export type { ChoicePickerProps, ChoiceSource, ChoiceValue } from '../shared/choiceSearch.ts'
export type { FieldChoice } from '../shared/contracts.ts'
export { refreshNavigationBadges } from '../shared/navigationBadges.ts'
export type { FormSurface, FormTab, NavigationBadge, ProfilePageProps, ResourcePresentation } from '../shared/contracts.ts'

export type { Field, FieldValue, ReactFieldProps, SettingComponentProps, SettingItem, SettingsSection, ShellProps, SlotProps } from '../shared/contracts.ts'
export { beginProgress, confirmAction, notify } from '../shared/feedback.ts'
export type { RecordDetailProps } from '../shared/recordDetail.ts'
export type { ConfirmationRequest, FeedbackOptions, FlintMountOptions, Notification } from '../shared/feedback.ts'
export { Shell } from './Shell.tsx'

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
