import { getGridBackgroundColumns } from './gridViews.ts'
import type { Page, Router } from '@inertiajs/core'
import { controlState, type FormField } from './formRules.ts'
import type { Field, FormLayout, FormProps, FormTab, ListProps, ListRecord, Resource, Values } from './contracts.ts'
import { formFields, type EditorState } from './editor.ts'
import { sectionControls } from './sectionEditor.ts'
import { feedbackWithin } from './feedback.ts'
import { fileUploadStatusLabel } from './fileField.ts'
import { display, rowActionTrigger } from './list.ts'
import { type Language, localized, translate } from './locale.ts'
import { keyboardModifiesClick } from './navigation.ts'
import { isDialogBackdrop, recordMediaSource } from './recordDetail.ts'

export interface FieldGroup {
  saveKey?: string
  controls?: ReturnType<typeof sectionControls>
  fields: FormField[]
  title?: string
  columns: number
  collapsible?: boolean
  collapsed?: boolean
}

export interface FormSection {
  key: string
  label: string
  groups: FieldGroup[]
  fields: FormField[]
  upload?: { label: string, failed: boolean }
}

// Only arrange controls already available for this operation. Unassigned
// fields go to General. A layout cannot publish another field.
export function arrangeFields(fields: FormField[], language: Language, layout?: FormLayout, common?: FormTab[]): FormSection[] {
  const remaining = new Map(fields.map(field => [field.key, field]))
  const sections: FormSection[] = []
  const columns = layout?.columns ?? 1
  function take(keys: string[] | null) {
    const result: FormField[] = []
    for (const key of keys ?? []) {
      const field = remaining.get(key)
      if (field) result.push(field)
      remaining.delete(key)
    }
    return result
  }
  for (const tab of layout?.tabs ?? common ?? []) {
    const groups: FieldGroup[] = []
    const ungrouped = take(tab.fields)
    if (ungrouped.length) groups.push({ fields: ungrouped, columns })
    for (const group of tab.sections ?? []) {
      const controls = take(group.fields)
      if (controls.length) groups.push({
        ...(group.saveIndependently && group.key && { saveKey: group.key }),
        fields: controls, title: localized(language, group.title, group.titles), columns: group.columns ?? columns,
        collapsible: group.collapsible, collapsed: group.collapsed,
      })
    }
    if (groups.length) sections.push({
      key: tab.key, label: localized(language, tab.title, tab.titles), groups,
      fields: groups.flatMap(group => group.fields),
    })
  }
  if (remaining.size || !sections.length) {
    const rest = [...remaining.values()]
    sections.unshift({ key: '', label: translate(language, 'General'), groups: [{ fields: rest, columns }], fields: rest })
  }
  return sections
}

export function formLayout(props: FormProps) {
  const p = props.resource.presentation
  return props.mode === 'create' ? p?.createLayout : p?.editLayout
}

// The standard breadcrumb renderer only links ancestors. Custom navigation
// may not render a return link at all, so keep the editor's fallback there.
export function hasFormReturnLink({ slots, breadcrumbs, resource, backUrl }: FormProps) {
  return !!slots?.breadcrumbs?.some(slot => slot.id === 'flint.breadcrumbs') &&
    !!breadcrumbs?.slice(0, -1).some(crumb => crumb.url === resource.url || (backUrl && crumb.url === backUrl))
}

// Scroll only the strip. A tab selected by validation can be outside its
// viewport while the keyboard focus must stay on a field farther down.
export function watchFormTabs(strip: HTMLElement | null) {
  if (!strip) return () => {}
  const reveal = () => {
    const tab = strip.querySelector<HTMLElement>('[aria-selected="true"]:not([hidden])')
    if (!tab || !strip.clientWidth) return
    const view = strip.getBoundingClientRect()
    const item = tab.getBoundingClientRect()
    if (item.left < view.left) strip.scrollLeft += item.left - view.left
    else if (item.right > view.right) strip.scrollLeft += Math.min(item.right - view.right, item.left - view.left)
  }
  const resize = new ResizeObserver(reveal)
  resize.observe(strip)
  const change = new MutationObserver(reveal)
  change.observe(strip, { subtree: true, childList: true, attributeFilter: ['aria-selected', 'hidden'] })
  return () => {
    resize.disconnect()
    change.disconnect()
  }
}

export function formSections(props: FormProps, language: Language, uploads: EditorState['tus'] = {}, values: Values = {}, state?: EditorState): FormSection[] {
  const fields = formFields(props, true).map(field => controlState(props, field, values))
  for (const group of props.reactive?.repeaters ?? []) {
    fields.push({
      key: group.key, label: group.label, labels: group.labels, kind: 'repeater', repeater: group,
      read: true, create: true, update: true, filter: false, nullable: false, required: group.min > 0,
    })
  }
  for (const field of props.resource.fields) {
    if (field.read && props.reactive?.fields?.some(f => f.key === field.key && f.computed)) {
      fields.push({ ...field, computed: true })
    }
  }
  const sections = arrangeFields(fields, language, formLayout(props), props.resource.presentation?.tabs)
  // A pending or failed upload blocks Save across all tabs. Keep the cause
  // visible without changing which field receives focus after validation.
  for (const section of sections) {
    if (state?.section) for (const group of section.groups) {
      if (group.saveKey) group.controls = sectionControls(state, group.saveKey, group.fields, language)
    }
    for (const field of section.fields) {
      const step = uploads[field.key]?.step
      if (!step || step === 'ready') continue
      section.upload = { label: translate(language, fileUploadStatusLabel[step]), failed: step === 'failed' }
      if (step === 'failed') break
    }
  }
  return sections
}

// Keep inactive controls mounted so tab changes preserve editor history and
// files, but remove empty destinations from keyboard navigation.
export function shownSection(section: FormSection) {
  return section.fields.some(field => !field.concealed) || section.groups.some(group => group.controls?.conflict)
}

export function invalidSection(section: FormSection, state: EditorState) {
  if (section.groups.some(group => group.controls?.conflict || group.controls?.error)) return true
  const errors = { ...state.errors, ...state.errorCodes, ...state.draft?.problems }
  return section.fields.some(field => !field.inactive && (errors[field.key] ||
    field.repeater && Object.keys(errors).some(key => key.startsWith(field.key + '.'))))
}

export function firstInvalidSection(sections: FormSection[], state: EditorState) {
  return sections.find(section => shownSection(section) && (state.validationSection
    ? section.groups.some(group => group.saveKey === state.validationSection)
    : invalidSection(section, state)))
}

// Custom controls can fail browser validation before the form submits. Reveal
// the first invalid field, even when it lives in an inactive tab.
export function revealInvalidTab(form: HTMLFormElement, select: (key: string) => void) {
  let focusing = false
  let reporting = false
  function onInvalid(event: Event) {
    const input = event.target
    if (!(input instanceof HTMLElement) || input.closest('form') !== form) return
    input.closest('details')?.setAttribute('open', '')
    const panel = input.closest<HTMLElement>('[role="tabpanel"]')
    if (!panel || !form.contains(panel) || !panel.hasAttribute('data-tab-key') || reporting) return
    event.preventDefault()
    if (focusing) return
    focusing = true
    select(panel.dataset.tabKey!)
    requestAnimationFrame(() => {
      if (form.isConnected) {
        input.focus()
        reporting = true
        if ('reportValidity' in input && typeof input.reportValidity === 'function') input.reportValidity()
        reporting = false
      }
      focusing = false
    })
  }
  form.addEventListener('invalid', onInvalid, true)
  return () => form.removeEventListener('invalid', onInvalid, true)
}

export function moveTab(event: KeyboardEvent, select: (key: string) => void) {
  const target = event.target
  if (!(target instanceof HTMLButtonElement)) return
  const buttons = Array.from(target.parentElement!.querySelectorAll<HTMLButtonElement>('[role="tab"]:not([hidden])'))
  const at = buttons.indexOf(target)
  let next: number
  switch (event.key) {
    case 'ArrowRight': next = (at + 1) % buttons.length; break
    case 'ArrowLeft': next = (at + buttons.length - 1) % buttons.length; break
    case 'Home': next = 0; break
    case 'End': next = buttons.length - 1; break
    default: return
  }
  event.preventDefault()
  select(buttons[next]!.value)
  buttons[next]!.focus()
}

export function recordTitle(resource: Resource, record?: FormProps['record'] | ListRecord | null, section?: EditorState['section']) {
  const key = resource.presentation?.titleField
  if (!key || !resource.fields.some(field => field.key === key && field.read && !field.hideOnDetail)) return
  const group = section && Object.values(section.base.sections).find(item => Object.hasOwn(item.values, key))
  const name = group ? group.values[key] : record?.values[key]
  return typeof name === 'string' && name.trim() ? name : undefined
}

export function previewField(resource: Resource, section: FormSection) {
  return section.fields.find(field => field.key === resource.presentation?.previewField &&
    field.read && !field.hideOnDetail && field.upload?.preview === 'image')
}

// Only use the authorized file URL or a local, unsaved selection. Object URLs
// live for exactly as long as the corresponding file preview.
export function watchPreview(file: File | undefined, current: unknown, show: (src: string) => void) {
  if (file) {
    const url = URL.createObjectURL(file)
    show(url)
    return () => URL.revokeObjectURL(url)
  }
  show(typeof current === 'string' ? recordMediaSource(current) : '')
}

interface ListBackground {
  surface: 'modal' | 'drawer'
  title: string
  columns: { key: string, label: string }[]
  rows: { id: string, values: Record<string, string> }[]
  position: ListPosition
}

type ListPosition = { top: number, gridTop: number, gridLeft: number }

// Associate the transition with the actual form response. No copy of a list,
// draft, or upload credential goes into history, storage or the form request.
const backgrounds = new WeakMap<Resource, ListBackground>()
type ToolbarControl = 'search' | 'filters'
const focusTargets = new WeakMap<Resource, { record: string, position?: ListPosition } | { control: ToolbarControl, filterIndex?: number }>()

// Bind focus to the destination resource just before a successful list visit
// replaces the toolbar. Interrupted visits and history restores don't inherit it.
export function afterListReset(resource: Resource, control: ToolbarControl, filterIndex?: number) {
  const trigger = document.activeElement
  return (page: Page) => {
    const next = page.props as Partial<ListProps>
    if (next.resource?.url === resource.url && next.page !== undefined && document.activeElement === trigger) {
      focusTargets.set(next.resource, { control, filterIndex })
    }
  }
}

export function openResourceForm(event: MouseEvent, router: Pick<Router, 'visit'>, props: ListProps,
  language: Language, row?: ListRecord) {
  if (event.defaultPrevented || keyboardModifiesClick(event)) return
  const link = event.target instanceof Element && event.target.closest('a')
  if (!(link instanceof HTMLAnchorElement)) return
  const mode = row ? 'edit' : 'create'
  const surface = props.resource.presentation?.[mode]
  event.preventDefault()
  const url = link.href
  if (surface !== 'modal' && surface !== 'drawer') {
    router.visit(url)
    return
  }
  const grid = link.closest('.flint-list')?.querySelector('.datagrid-scroll')
  const position = { top: window.scrollY, gridTop: grid?.scrollTop ?? 0, gridLeft: grid?.scrollLeft ?? 0 }
  router.visit(url, {
    onBeforeUpdate(page) {
      if (page.component !== 'Flint/Resources/Form') return
      const form = page.props as Partial<FormProps>
      const resource = form.resource
      if (!resource || resource.url !== props.resource.url || form.mode !== mode ||
        form.record?.id !== row?.id || resource.presentation?.[mode] !== surface) return
      const fields = getGridBackgroundColumns(props).filter(field => !field.upload && !field.display)
      const columns = fields.map(field => ({ key: field.key, label: localized(language, field.label, field.labels) }))
      const rows = props.gridScroll?.data ?? props.rows ?? []
      // Keep the selected row in the bounded, non-interactive background even
      // when an infinite list has already loaded hundreds of rows.
      const start = Math.max(0, rows.findIndex(item => item.id === row?.id) - 4)
      backgrounds.set(resource, {
        surface, position, title: localized(language, resource.title, resource.titles), columns,
        rows: rows.slice(start, start + 16).map(item => ({
          id: item.id, values: Object.fromEntries(fields.map(({ key, currency }) => [key, display(item.values[key], language, currency)])),
        })),
      })
    },
  })
}

export function formBackground(resource: Resource) {
  return backgrounds.get(resource)
}

export function openFormDialog(dialog: HTMLDialogElement, dismiss: () => void, trigger?: HTMLElement) {
  const abort = new AbortController()
  const { signal } = abort
  let down = false
  dialog.addEventListener('cancel', event => {
    event.preventDefault()
    dismiss()
  }, { signal })
  dialog.addEventListener('pointerdown', event => {
    down = event.button === 0 && isDialogBackdrop(event)
  }, { signal })
  dialog.addEventListener('click', event => {
    if (down && isDialogBackdrop(event)) dismiss()
    down = false
  }, { signal })
  dialog.showModal()
  // Mobile browsers can keep 100dvh unchanged while the keyboard covers the
  // bottom of a dialog. Follow only the unobscured viewport at normal zoom.
  const viewport = window.visualViewport
  if (viewport) {
    const fit = () => {
      if (viewport.scale !== 1 || viewport.height >= window.innerHeight) {
        dialog.style.removeProperty('--flint-editor-height')
        dialog.style.removeProperty('--flint-editor-top')
        return
      }
      dialog.style.setProperty('--flint-editor-height', viewport.height + 'px')
      dialog.style.setProperty('--flint-editor-top', viewport.offsetTop + 'px')
    }
    viewport.addEventListener('resize', fit, { signal })
    viewport.addEventListener('scroll', fit, { signal })
    fit()
  }
  const restoreFeedback = feedbackWithin(dialog)
  return () => {
    restoreFeedback?.()
    abort.abort()
    dialog.style.removeProperty('--flint-editor-height')
    dialog.style.removeProperty('--flint-editor-top')
    dialog.close()
    if (trigger?.isConnected) trigger.focus({ preventScroll: true })
  }
}

// An updated list can remove the button that opened an action dialog.
export function openActionDialog(dialog: HTMLDialogElement, dismiss: () => void, trigger?: HTMLElement,
  fallback?: () => HTMLElement | null) {
  const close = openFormDialog(dialog, dismiss, trigger)
  const href = window.location.href
  return () => {
    close()
    requestAnimationFrame(() => {
      if (window.location.href !== href || document.activeElement !== document.body) return
      const target = trigger?.isConnected && !trigger.matches(':disabled') ? trigger : fallback?.()
        ?? document.querySelector<HTMLElement>('.flint-record-detail[open] > header button:not(:disabled)')
        ?? document.querySelector<HTMLElement>('[data-flint-list-heading]')
      target?.focus({ preventScroll: true })
    })
  }
}

export function manageFormDialog(dialog: HTMLDialogElement, props: FormProps, dismiss: () => void, router: Pick<Router, 'on'>) {
  const off = router.on('beforeUpdate', event => {
    const page = event.detail.page
    const resource = (page.props as Partial<ListProps>).resource
    if (page.component === 'Flint/Resources/Index' && resource?.url === props.resource.url) {
      focusTargets.set(resource, { record: props.record?.id ?? '', position: backgrounds.get(props.resource)?.position })
    }
  })
  const close = openFormDialog(dialog, dismiss)
  return () => {
    off()
    backgrounds.delete(props.resource)
    close()
  }
}

export function restoreListFocus(resource: Resource) {
  const focus = focusTargets.get(resource)
  if (!focus) return
  focusTargets.delete(resource)
  if ('control' in focus) {
    if (document.activeElement !== document.body) return
    if (focus.filterIndex !== undefined) {
      const buttons = document.querySelectorAll<HTMLButtonElement>('.flint-active-filters button')
      if (buttons.length) {
        buttons[Math.min(focus.filterIndex, buttons.length - 1)].focus()
        return
      }
    }
    const selector = focus.control === 'search' ? '.flint-list-search input' : '[aria-controls="flint-list-filters"]'
    document.querySelector<HTMLElement>(selector)?.focus()
    return
  }
  const target = document.querySelector<HTMLElement>('[data-flint-form-trigger="' + CSS.escape(focus.record) + '"]')
  const heading = document.querySelector<HTMLElement>('[data-flint-list-heading]')
  const visible = target && rowActionTrigger(target)
  if (visible?.getClientRects().length) {
    if (focus.position) {
      const grid = visible.closest('.flint-list')?.querySelector('.datagrid-scroll')
      grid?.scrollTo(focus.position.gridLeft, focus.position.gridTop)
      window.scrollTo(0, focus.position.top)
    }
    visible.focus({ preventScroll: true })
    visible.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }
  else heading?.focus()
}
