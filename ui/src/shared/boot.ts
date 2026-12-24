import type { Router } from '@inertiajs/core'

import type { ShellProps } from './contracts.ts'
import { installFeedback, notifyServer, type FlintMountOptions } from './feedback.ts'
import { registerIcons } from './icons.ts'
import { currentLocale, ensureLocale, registerMessages, translate } from './locale.ts'
import { installNavigationBadges } from './navigationBadges.ts'
import { installSettingsNavigation } from './settingsDraft.ts'

export { ensureLocale }

export function bootPanel(
  router: Router, props: ShellProps & Record<string, unknown>, notification: unknown, options: FlintMountOptions,
  catalogs: Record<string, Record<string, string>>,
) {
  for (const [locale, messages] of Object.entries(catalogs)) registerMessages(locale, messages)
  if (options.icons) registerIcons(options.icons)
  if (props.icons) registerIcons(props.icons)
  if (props.navigationBadges) installNavigationBadges(router)
  currentLocale.initialize(router, props)
  installFeedback(router, message => translate(currentLocale.getState().language, message), options.feedback)
  notifyServer(notification)
  installSettingsNavigation(router, props)
}
