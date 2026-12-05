import './rolePreview.css'
import { localized, type Language } from './locale.ts'

type Status = 'allowed' | 'denied' | 'depends' | 'inactive'
type Choice = { id: string, name: string }
type Action = { permission: string, label: string, status: Status }
type Destination = { title: string, titles?: Partial<Record<Language, string>>, status: Status, actions?: Action[] }
type Catalog = { roles: Choice[], role?: Choice, pages?: Destination[], permissions?: Action[] }
type Translate = (text: string) => string

const russian: Record<string, string> = {
  'Role preview': 'Предпросмотр роли',
  'Read only. Your account and roles do not change.': 'Только чтение. Ваша учётная запись и её роли не меняются.',
  'Choose a role': 'Выберите роль',
  'Open preview': 'Открыть предпросмотр',
  'Exit preview': 'Выйти из предпросмотра',
  'Preview mode': 'Режим просмотра',
  'Preview menu': 'Меню предпросмотра',
  'Loading…': 'Загрузка…',
  'Role preview is unavailable.': 'Предпросмотр роли недоступен.',
  'Allowed by this role': 'Разрешено этой ролью',
  'Not granted by this role': 'Не выдано этой роли',
  'Depends on application rules': 'Зависит от правил приложения',
  'Inactive permission': 'Неактивное разрешение',
  'Demo only. No live records are loaded.': 'Это демо. Реальные записи не загружаются.',
  'Permission summary': 'Сводка разрешений',
}
export const rolePreviewLabel = (language: Language) => language === 'ru' ? russian['Role preview']! : 'Role preview'

const openEvent = 'flint:open-role-preview'
export function requestRolePreview(trigger: HTMLElement) {
  document.dispatchEvent(new CustomEvent(openEvent, { detail: trigger }))
}

const statusLabels: Record<Status, string> = {
  allowed: 'Allowed by this role', denied: 'Not granted by this role',
  depends: 'Depends on application rules', inactive: 'Inactive permission',
}

const node = <K extends keyof HTMLElementTagNameMap>(name: K, text = '', className = '') => {
  const el = document.createElement(name)
  el.textContent = text
  el.className = className
  return el
}
const button = (text: string, className = 'flint-button flint-button-secondary') => {
  const el = node('button', text, className)
  el.type = 'button'
  return el
}

export function installRolePreview(container: HTMLElement, endpoint: string, translate: Translate, language: Language) {
  const t = (text: string) => language === 'ru' ? russian[text] ?? translate(text) : text
  const picker = node('dialog', '', 'flint-role-dialog')
  const simulator = node('dialog', '', 'flint-role-stage')
  const exit = node('dialog', '', 'flint-role-dialog')
  const title = t('Role preview')
  const description = t('Read only. Your account and roles do not change.')
  for (const dialog of [picker, simulator, exit]) dialog.setAttribute('aria-label', title)
  container.append(picker, simulator, exit)

  const message = node('p', '', 'flint-role-error')
  message.setAttribute('role', 'status')
  const label = node('label', t('Choose a role'))
  const select = node('select')
  label.append(select)
  const footer = node('footer')
  const launch = button(t('Open preview'), 'flint-button')
  const cancel = button(t('Cancel'))
  footer.append(cancel, launch)
  picker.append(node('h2', title), node('p', description), label, message, footer)
  cancel.onclick = () => picker.close()
  let trigger: HTMLElement | undefined
  let work: AbortController | undefined
  let pending = false

  const controls = () => {
    select.disabled = pending || select.options.length < 2
    launch.disabled = pending || !select.value
  }

  async function fetchCatalog(id?: string): Promise<Catalog> {
    work?.abort()
    const controller = new AbortController()
    work = controller
    const url = new URL(endpoint, location.origin)
    if (id) url.searchParams.set('role', id)
    const response = await fetch(url, { headers: { Accept: 'application/json' }, cache: 'no-store', signal: controller.signal })
    if (!response.ok || !response.headers.get('content-type')?.includes('application/json')) throw new Error('preview unavailable')
    return await response.json() as Catalog
  }

  async function open(event: Event) {
    if (picker.open || simulator.open) return
    trigger = (event as CustomEvent<HTMLElement>).detail
    select.replaceChildren(new Option(t('Choose a role'), ''))
    message.textContent = t('Loading…')
    pending = true
    controls()
    picker.showModal()
    try {
      const catalog = await fetchCatalog()
      if (!picker.open) return
      for (const role of catalog.roles) select.add(new Option(role.name, role.id))
      message.textContent = catalog.roles.length ? '' : t('No roles.')
    } catch (error) {
      if (!aborted(error)) message.textContent = t('Role preview is unavailable.')
    } finally {
      pending = false
      controls()
    }
  }
  select.onchange = controls

  function confirmation(data: Catalog, badge: HTMLButtonElement) {
    const footer = node('footer')
    const keep = button(t('Cancel'))
    keep.onclick = () => exit.close()
    const finish = button(t('Exit preview'), 'flint-button flint-button-danger')
    finish.onclick = () => {
      exit.close()
      simulator.close()
      simulator.replaceChildren()
      trigger?.focus()
    }
    footer.append(keep, finish)
    exit.replaceChildren(node('h2', title), node('p', description), node('strong', data.role?.name), footer)
    badge.onclick = () => { if (!exit.open) exit.showModal() }
    simulator.oncancel = event => {
      event.preventDefault()
      badge.click()
    }
  }

  function render(data: Catalog) {
    const role = data.role
    if (!role) throw new Error('missing role')
    const badge = button(t('Preview mode') + ': ' + role.name, 'flint-button flint-button-secondary flint-role-badge')
    badge.setAttribute('aria-haspopup', 'dialog')
    const header = node('header')
    header.append(node('strong', title), badge)
    const nav = node('nav')
    nav.setAttribute('aria-label', t('Preview menu'))
    const content = node('section')
    content.setAttribute('aria-live', 'polite')
    const panels = node('div', '', 'flint-role-panels')
    panels.append(nav, content)
    simulator.replaceChildren(header, node('p', description, 'flint-role-notice'), panels)
    const pages = data.pages ?? []
    const list = node('ul', '', 'flint-role-permissions')
    for (const item of data.permissions ?? []) {
      list.append(node('li', item.permission + ' · ' + t(statusLabels[item.status])))
    }
    const pageTitle = (page: Destination) => localized(language, page.title, page.titles) || page.title
    const showPage = (page: Destination, current: HTMLButtonElement) => {
      nav.querySelectorAll('button').forEach(entry => entry.removeAttribute('aria-current'))
      current.setAttribute('aria-current', 'page')
      const actions = node('ul', '', 'flint-role-permissions')
      for (const action of page.actions ?? []) {
        const li = node('li')
        const sampleAction = button(t(action.label))
        sampleAction.disabled = true
        li.append(sampleAction, node('small', t(statusLabels[action.status])))
        actions.append(li)
      }
      content.replaceChildren(node('h2', pageTitle(page)), node('p', t(statusLabels[page.status])),
        node('p', t('Demo only. No live records are loaded.')), actions)
    }
    let first: HTMLButtonElement | undefined
    for (const page of pages) {
      if (page.status === 'denied' || page.status === 'inactive') continue
      const entry = button(pageTitle(page))
      entry.onclick = () => showPage(page, entry)
      nav.append(entry)
      first ??= entry
    }
    const overview = button(t('Permission summary'))
    overview.onclick = () => {
      nav.querySelectorAll('button').forEach(entry => entry.removeAttribute('aria-current'))
      overview.setAttribute('aria-current', 'page')
      const blocked = node('ul', '', 'flint-role-permissions')
      for (const page of pages.filter(p => p.status === 'denied' || p.status === 'inactive')) {
        blocked.append(node('li', pageTitle(page) + ' · ' + t(statusLabels[page.status])))
      }
      content.replaceChildren(node('h2', t('Permission summary')), list.cloneNode(true), blocked)
    }
    nav.append(overview)
    confirmation(data, badge)
    const initial = first ?? overview
    initial.click()
  }

  launch.onclick = async () => {
    if (pending || !select.value) return
    pending = true
    controls()
    try {
      const data = await fetchCatalog(select.value)
      if (!picker.open) return
      render(data)
      picker.close()
      simulator.showModal()
      simulator.querySelector<HTMLButtonElement>('.flint-role-badge')?.focus()
    } catch (error) {
      if (!aborted(error)) message.textContent = t('Role preview is unavailable.')
    } finally {
      pending = false
      controls()
    }
  }
  picker.onclose = () => {
    if (!picker.open && !simulator.open) {
      work?.abort()
      trigger?.focus()
    }
  }
  document.addEventListener(openEvent, open)
  return () => {
    work?.abort()
    document.removeEventListener(openEvent, open)
    for (const dialog of [exit, simulator, picker]) dialog.remove()
  }
}

function aborted(error: unknown) {
  return error instanceof DOMException && error.name === 'AbortError'
}
