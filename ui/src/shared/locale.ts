import { panelURL } from './panelPath.ts'

import type { FailureDetails, Localized, ShellProps } from './contracts.ts'
import { notifyServer, readNotification } from './feedback.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export interface LocaleRouter {
  reload(options?: {
    only?: string[]
    preserveErrors?: boolean
    showProgress?: boolean
    onStart?: () => void
    onBeforeUpdate?: (page: { props: Record<string, unknown>; onceProps?: Record<string, { prop?: string | number }> }) => void
    onHttpException?: () => boolean
    onNetworkError?: () => boolean
    onFinish?: (visit: { cancelled?: boolean; interrupted?: boolean }) => void
  }): void
}

export type Language = string
export type Parameters = Record<string, string | number>

export interface LocaleSpec {
  code: string
  label: string
  shortLabel?: string
  dir?: 'ltr' | 'rtl'
}

export const defaultLocales: readonly LocaleSpec[] = [
  { code: 'en', label: 'English', shortLabel: 'EN' },
  { code: 'ru', label: 'Русский', shortLabel: 'RU' },
]

const localeTagPattern = /^[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8}){0,3}$/

export function normalizeLocaleTag(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined
  const trimmed = value.trim()
  if (!trimmed || trimmed.length > 32 || !localeTagPattern.test(trimmed)) return undefined
  return trimmed
}

function localeKey(language: Language): string {
  return language.trim().toLowerCase()
}

function baseLocale(key: string): string {
  const dash = key.indexOf('-')
  return dash > 0 ? key.slice(0, dash) : key
}

// Built-in non-English catalogs load on demand so cold English visits never download them.
const builtInCatalogs = new Map<string, Record<string, string>>()
const builtInLoaders: Record<string, () => Promise<Record<string, string>>> = {
  ru: () => import('./locales/ru.ts').then(module => module.russianMessages),
}
const pendingLoads = new Map<string, Promise<void>>()

export function ensureLocale(language: Language): Promise<void> {
  const base = baseLocale(localeKey(language))
  if (builtInCatalogs.has(base) || !Object.hasOwn(builtInLoaders, base)) return Promise.resolve()
  const existing = pendingLoads.get(base)
  if (existing) return existing
  const promise = builtInLoaders[base]!().then(messages => {
    builtInCatalogs.set(base, messages)
    pendingLoads.delete(base)
    if (baseLocale(localeKey(state.language)) === base) {
      for (const subscriber of subscribers) subscriber()
    }
  }, error => {
    pendingLoads.delete(base)
    throw error
  })
  pendingLoads.set(base, promise)
  return promise
}

// Registered application text is separate from built-in panel copy. An
// unrelated Flint message must never rename a host destination or widget.
const catalogs = new Map<string, Record<string, string>>()

export function registerMessages(locale: Language, messages: Record<string, string>) {
  const tag = normalizeLocaleTag(locale)
  if (!tag) throw new Error(`Invalid locale code: ${String(locale)}`)
  const key = tag.toLowerCase()
  catalogs.set(key, { ...catalogs.get(key), ...messages })
}

function lookupHostMessage(key: string, message: string): string | undefined {
  const exact = catalogs.get(key)
  if (exact && Object.hasOwn(exact, message)) return exact[message]
  const dash = key.indexOf('-')
  if (dash > 0) {
    const base = catalogs.get(key.slice(0, dash))
    if (base && Object.hasOwn(base, message)) return base[message]
  }
  return undefined
}

function lookupBuiltInMessage(key: string, message: string): string | undefined {
  const catalog = builtInCatalogs.get(baseLocale(key))
  if (catalog && Object.hasOwn(catalog, message)) return catalog[message]
  return undefined
}

function lookupCatalog(key: string, message: string) {
  return lookupHostMessage(key, message) ?? lookupBuiltInMessage(key, message)
}

const errors: Record<string, string> = {
  workspace_save_failed: 'Could not save settings.',
  workspace_changed: 'These settings changed elsewhere. Reload to review them.',
  workspace_too_large: 'These settings exceed the size limit.',
  invalid_workspace: 'Invalid workspace settings.',
  invalid_filters: 'Invalid filters. Check the URL or reset the filters.',
  invalid_request: 'Invalid panel request.',
  invalid_import: 'Invalid import file or column mapping.',
  import_stale: 'The import preview is out of date. Preview the file again.',
  import_limit: 'The import exceeds the configured limits.',
  import_max_length: 'Use at most {limit} characters.',
  invalid_value: 'Provide a valid value.',
  unavailable_relation: 'No available record matches this value.',
  duplicate_key: 'The file repeats this match key.',
  duplicate_value: 'The file repeats this unique value.',
  ambiguous_match: 'More than one record matches this key.',
  trashed_match: 'A matching record is in the trash.',
  unique_conflict: 'This value is already in use.',
  operation_denied: 'This operation is unavailable.',
  request_too_large: 'The panel request is too large.',
  delete_values: 'A delete request cannot contain field values.',
  check_fields: 'Check the submitted fields.',
  record_changed: 'This record changed since you opened it.',
  field_too_long: 'The character limit has been exceeded.',
  field_required: 'This field is required.',
  field_value_required: 'Enter a value for this field.',
  invalid_text: 'Enter a valid text value.',
  invalid_html: 'Enter HTML as text.',
  invalid_richtext: 'Enter valid formatted text (up to 32 KB).',
  invalid_textarea: 'Enter a valid text value.',
  invalid_boolean: 'Choose a valid boolean value.',
  price_changed: 'The price changed. Review the new amount and save again.',
  invalid_slug: 'Use lowercase letters, numbers and single hyphens.',
  invalid_choice: 'Select an available option.',
  invalid_integer: 'Enter a valid integer.',
  field_readonly: 'This field cannot be changed.',
  unknown_field: 'This field is unknown.',
  invalid_revision: 'The revision is invalid.',
  invalid_snapshot: 'Reopen the record before saving.',
  invalid_section_values: 'Provide the values for this section.',
  invalid_palette: 'Choose a supported palette.',
  invalid_fill: 'Choose a supported button fill.',
  invalid_background_fill: 'Choose a supported background fill.',
  invalid_background_intensity: 'Choose an intensity from 0 to 100.',
  invalid_color: 'Enter a color in #RRGGBB format.',
  invalid_mode: 'Choose system, light, or dark.',
  appearance_changed: 'The project appearance changed since you opened it.',
  appearance_forbidden: 'You cannot change the project appearance.',
  appearance_signin: 'Sign in to save your appearance.',
  session_expired: 'Your session expired. Sign in again before retrying.',
  operation_failed: 'The operation could not be completed.',
  unconfirmed_mutation: 'The result could not be confirmed. Check the record before retrying.',
  unauthenticated: 'Sign in to continue.',
  sso_unavailable: 'SSO verification is temporarily unavailable. Your changes were not saved. Try again.',
}

function interpolate(message: string, parameters?: Parameters) {
  return parameters ? message.replace(/\{(\w+)\}/g, (_, name) => String(parameters[name] ?? `{${name}}`)) : message
}

export function translate(language: Language, message: string, parameters?: Parameters) {
  const found = lookupCatalog(localeKey(language), message)
  return interpolate(found ?? message, parameters)
}

export function localized(language: Language, fallback: string, choices?: Localized) {
  if (!choices) return fallback
  const exact = choices[language]
  if (exact) return exact
  const dash = language.indexOf('-')
  if (dash > 0) {
    const base = choices[language.slice(0, dash)]
    if (base) return base
  }
  return fallback
}

export function hostLabel(language: Language, label: string, labels?: Localized) {
  return localized(language, lookupHostMessage(localeKey(language), label) ?? label, labels)
}

export function localizedTitle(language: Language, { title, titles }: { title: string, titles?: Localized }) {
  return hostLabel(language, title, titles)
}

export function localizedError(language: Language, fallback = '', code?: string, parameters?: Parameters) {
  const english = code && Object.hasOwn(errors, code) ? errors[code] : undefined
  if (!english) return fallback
  const key = localeKey(language)
  const translated = lookupCatalog(key, `error.${code}`)
    ?? (key !== 'en' && !key.startsWith('en-') ? lookupCatalog(key, english) : undefined)
  if (translated !== undefined) return interpolate(translated, parameters)
  return interpolate(fallback || english, parameters)
}

function pluralCategory(language: Language, count: number): Intl.LDMLPluralRule {
  try {
    return new Intl.PluralRules(language).select(count)
  } catch {
    return count === 1 ? 'one' : 'other'
  }
}

export function recordCount(language: Language, count: number) {
  const key = localeKey(language)
  const form = pluralCategory(language, count)
  const custom = lookupCatalog(key, `recordCount.${form}`) ?? lookupCatalog(key, 'recordCount.other')
  if (custom) return interpolate(custom, { count })
  if (key === 'ru' || key.startsWith('ru-')) {
    return `${count} ${form === 'one' ? 'запись' : form === 'few' ? 'записи' : 'записей'}`
  }
  return `${count} ${count === 1 ? 'record' : 'records'}`
}

export interface LocaleState {
  language: Language
  revision: string
  saving: boolean
  error: string
  locales: readonly LocaleSpec[]
}

let state: LocaleState = { language: 'en', revision: '0', saving: false, error: '', locales: defaultLocales }
let feedbackMessages: ShellProps['feedbackMessages']
let localeRouter: LocaleRouter | undefined
let serverLocaleMessages = false
const subscribers = new Set<() => void>()

function validLocales(value: unknown): readonly LocaleSpec[] | undefined {
  if (!Array.isArray(value) || value.length === 0) return undefined
  const items: LocaleSpec[] = []
  for (const raw of value) {
    if (!raw || typeof raw !== 'object') continue
    const entry = raw as Partial<LocaleSpec>
    const code = normalizeLocaleTag(entry.code)
    const label = typeof entry.label === 'string' ? entry.label.trim() : ''
    if (!code || !label) continue
    items.push({
      code,
      label,
      ...(typeof entry.shortLabel === 'string' && entry.shortLabel.trim() ? { shortLabel: entry.shortLabel.trim() } : {}),
      ...(entry.dir === 'ltr' || entry.dir === 'rtl' ? { dir: entry.dir } : {}),
    })
  }
  return items.length > 0 ? items : undefined
}

function applyLocaleMessages(language: Language, messages: unknown) {
  if (!messages || typeof messages !== 'object' || Array.isArray(messages)) return
  serverLocaleMessages = true
  const dict: Record<string, string> = {}
  let count = 0
  for (const [k, v] of Object.entries(messages as Record<string, unknown>)) {
    if (typeof v === 'string') {
      dict[k] = v
      count++
    }
  }
  if (count > 0) registerMessages(language, dict)
}

function publish(patch: Partial<LocaleState>) {
  state = { ...state, ...patch }
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.lang = state.language
    const hasDir = state.locales.some(item => item.dir === 'rtl' || item.dir === 'ltr')
    if (hasDir) {
      const current = state.locales.find(item => localeKey(item.code) === localeKey(state.language))
      document.documentElement.dir = current?.dir ?? 'ltr'
    }
  }
  for (const subscriber of subscribers) subscriber()
}

function localePreference(language: unknown, revision: unknown): Pick<LocaleState, 'language' | 'revision'> | undefined {
  const normalized = normalizeLocaleTag(language)
  if (!normalized) return
  if (typeof revision !== 'string' || !/^\d+$/.test(revision)) return
  return { language: normalized, revision }
}

function hasCatalog(messages: unknown): messages is NonNullable<ShellProps['feedbackMessages']> {
  return Boolean(messages && typeof messages === 'object' && !Array.isArray(messages))
}

function receive(
  locale: unknown,
  localeRevision: unknown,
  messages: ShellProps['feedbackMessages'],
  locales?: unknown,
  localeMessages?: unknown,
) {
  const parsedLocales = validLocales(locales)
  const localesChanged = Boolean(parsedLocales && JSON.stringify(parsedLocales) !== JSON.stringify(state.locales))
  const preference = localePreference(locale, localeRevision)
  if (!preference) {
    if (localesChanged && parsedLocales) publish({ locales: parsedLocales })
    return
  }
  const { language, revision } = preference
  if (BigInt(revision) < BigInt(state.revision)) {
    if (localesChanged && parsedLocales) publish({ locales: parsedLocales })
    return
  }
  // A partial response can still contain the previous catalog after Inertia merges its props.
  if (language !== state.language && (!hasCatalog(messages) || messages === feedbackMessages)) {
    if (localesChanged && parsedLocales) publish({ locales: parsedLocales })
    return
  }
  if (hasCatalog(messages)) feedbackMessages = messages
  applyLocaleMessages(language, localeMessages)
  void ensureLocale(language).catch(() => {})
  if (language !== state.language || revision !== state.revision || localesChanged) {
    publish({
      language,
      revision,
      error: '',
      ...(parsedLocales ? { locales: parsedLocales } : {}),
    })
  }
}

function reloadCatalog(isActive: () => boolean) {
  return new Promise<void>(resolve => {
    let started = false
    let fresh: ShellProps | undefined
    const only = ['locale', 'localeRevision', 'feedbackMessages']
    if (serverLocaleMessages) only.push('localeMessages')
    // Account form labels and validation messages are localized on the server.
    if (globalThis.location?.pathname === panelURL('/auth/account')) only.push('accountSecurity')
    localeRouter?.reload({
      only,
      preserveErrors: true,
      showProgress: true,
      onStart: () => { started = true },
      onBeforeUpdate: page => {
        const props = page.props as ShellProps
        const key = `flint.feedbackMessages.${props.locale}.${props.localeRevision}`
        if (isActive() && page.onceProps?.[key]?.prop === 'feedbackMessages' && hasCatalog(props.feedbackMessages)) {
          fresh = props
        }
      },
      onHttpException: () => false,
      onNetworkError: () => false,
      onFinish: visit => {
        // onSuccess is skipped if the preserved editor errors are still present.
        if (fresh && isActive() && !visit.cancelled && !visit.interrupted) {
          receive(fresh.locale, fresh.localeRevision, fresh.feedbackMessages, fresh.locales, fresh.localeMessages)
        }
        resolve()
      },
    })
    // A host before hook can prevent the reload without calling onFinish.
    if (!started) resolve()
  })
}

export function feedbackMessage(key: string) {
  return readNotification(feedbackMessages?.[key])
}

export const currentLocale = {
  initialize(router: LocaleRouter, props: ShellProps) {
    localeRouter = router
    serverLocaleMessages = props.localeMessages !== undefined
    receive(props.locale ?? 'en', props.localeRevision ?? '0', props.feedbackMessages, props.locales, props.localeMessages)
  },
  getState: () => state,
  subscribe(subscriber: () => void) {
    subscribers.add(subscriber)
    return () => { subscribers.delete(subscriber) }
  },
  receive(props: ShellProps) {
    receive(props.locale ?? 'en', props.localeRevision ?? '0', props.feedbackMessages, props.locales, props.localeMessages)
  },
  async save(url: string, locale: Language) {
    if (state.saving || state.language === locale) return
    const source = typeof window === 'undefined' ? undefined : window.location.href
    const isActive = () => source === undefined || window.location.href === source
    publish({ saving: true, error: '' })
    const reportFailure = (value?: unknown, details?: FailureDetails) => {
      const notice = readNotification(value) ?? feedbackMessage('Could not confirm the language change.')
      publish({ error: notice?.message ?? 'Could not save the language.' })
      notifyServer(notice, details)
    }
    try {
      const [{ response, data }] = await Promise.all([
        requestJSON<Pick<ShellProps, 'locale' | 'localeRevision'> & { syncWarning?: unknown }>(
          url, 'POST', { locale }, { 'X-Flint-Feedback-Catalog': 'inertia' },
        ),
        ensureLocale(locale).catch(() => {}),
      ])
      const saved = localePreference(data.locale, data.localeRevision)
      if (!response.ok || !saved) {
        reportFailure(response.ok || response.status >= 500 ? undefined : readNotification(data.notification) ?? rejectionNotice(response.status), data)
        return
      }
      if (BigInt(state.revision) < BigInt(saved.revision) && isActive()) {
        await reloadCatalog(isActive).catch(() => {})
      }
      const synchronized = state.revision === saved.revision && state.language === saved.language && hasCatalog(feedbackMessages)
      if (synchronized || BigInt(state.revision) > BigInt(saved.revision)) return
      const warning = readNotification(data.syncWarning)
      publish({ error: warning?.message ?? 'Could not update the panel language.' })
      notifyServer(warning)
    } catch {
      reportFailure()
    } finally {
      publish({ saving: false })
    }
  },
}
