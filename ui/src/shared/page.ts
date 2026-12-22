import type { NavigationLink, ShellProps } from './contracts.ts'
import { localizedTitle, type Language } from './locale.ts'

// Only the stock trail is guaranteed to link each authorized ancestor.
export function hasBreadcrumbLink({ slots, breadcrumbs }: ShellProps, ...urls: (string | undefined)[]) {
  return !!slots?.breadcrumbs?.some(slot => slot.id === 'flint.breadcrumbs') &&
    !!breadcrumbs?.slice(0, -1).some(crumb => crumb.url && urls.includes(crumb.url))
}

export function pageBack(shell: ShellProps, back: NavigationLink | undefined, language: Language) {
  if (!back?.url || hasBreadcrumbLink(shell, back.url)) return
  return { url: back.url, label: localizedTitle(language, back) }
}

/** Inertia props of an application screen registered with flint.Page. */
export interface PageProps<T = null> extends ShellProps {
  page: { title: string, tooltip?: string, back?: NavigationLink }
  data: T
}

// Shell passes its props to slots. Do not forward application data, form
// errors or other page-specific props to these components.
const shellFields: Record<keyof ShellProps, true> = {
  assistant: true, operationCenter: true, notificationCenter: true, recordNavigation: true, workspace: true,
  navigation: true, navigationGroups: true, navigationBadges: true, headerLinks: true, searchItems: true,
  breadcrumbs: true, homeUrl: true, appearance: true, icons: true, rolePreviewUrl: true, dashboardUrl: true,
  layoutNotice: true, profile: true, brand: true, locale: true, localeRevision: true,
  locales: true, localeMessages: true,
  feedbackMessages: true, localeUrl: true, themeUrl: true, activeUrl: true, flintVersion: true,
  flintDevelopment: true, slots: true, slotProps: true, settingsItems: true,
  settingsFormActions: true, settingsSection: true,
}

export function pageShell(props: Partial<PageProps<unknown>>): ShellProps & { title: string } {
  const common = Object.entries(props).filter(([name]) => Object.hasOwn(shellFields, name))
  // Low-level Route handlers can render an automatic page without PageOptions.
  const title = props.page?.title ?? props.breadcrumbs?.at(-1)?.title ?? ''
  return { ...Object.fromEntries(common), title }
}
