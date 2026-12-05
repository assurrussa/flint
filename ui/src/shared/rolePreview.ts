import './rolePreview.css'
import type { Language } from './locale.ts'

type Choice = { id: string, name: string }
type Translate = (text: string) => string

const russian: Record<string, string> = {
  'Role preview': 'Предпросмотр роли',
  'Read only. Your account and roles do not change.': 'Только чтение. Ваша учётная запись и её роли не меняются.',
  'Choose a role': 'Выберите роль',
  'Open preview': 'Открыть предпросмотр',
  'Exit preview': 'Выйти из предпросмотра',
  'Preview as': 'Просмотр как',
  'Loading…': 'Загрузка…',
  'Role preview is unavailable.': 'Предпросмотр роли недоступен.',
  'Depends on application rules': 'Зависит от правил приложения',
  'Role grants shown here do not verify access to individual records. No live records are loaded.': 'Здесь показаны права роли. Доступ к отдельным записям не проверяется, реальные данные не загружаются.',
  'No matching roles.': 'Нет подходящих ролей.',
  'Search roles': 'Поиск ролей',
  'View list': 'Смотреть список',
  'Manage': 'Управлять',
}

export const previewText = (language: Language, text: string, fallback?: Translate) =>
  language === 'ru' ? russian[text] ?? fallback?.(text) ?? text : text
export const rolePreviewLabel = (language: Language) => previewText(language, 'Role preview')

const openEvent = 'flint:open-role-preview'
export function requestRolePreview(trigger: HTMLElement) {
  document.dispatchEvent(new CustomEvent(openEvent, { detail: trigger }))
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
  const t = (text: string) => previewText(language, text, translate)
  const picker = node('dialog', '', 'flint-role-dialog')
  const title = t('Role preview')
  picker.setAttribute('aria-label', title)
  container.append(picker)
  const message = node('p', '', 'flint-role-error')
  message.setAttribute('role', 'status')
  const search = node('input')
  search.type = 'search'
  search.setAttribute('aria-label', t('Search roles'))
  search.placeholder = t('Search roles')
  const choices = node('fieldset', '', 'flint-role-choices')
  choices.append(node('legend', t('Choose a role')))
  const list = node('div', '', 'flint-role-listbox')
  choices.append(list)
  const footer = node('footer')
  const launch = button(t('Open preview'), 'flint-button')
  const cancel = button(t('Cancel'))
  footer.append(cancel, launch)
  picker.append(node('h2', title), node('p', t('Read only. Your account and roles do not change.')), search, choices, message, footer)
  cancel.onclick = () => picker.close()
  let trigger: HTMLElement | undefined
  let work: AbortController | undefined
  let roles: Choice[] = []
  let chosen = ''

  function showChoices() {
    const term = search.value.trim().toLocaleLowerCase()
    const visible = roles.filter(role => role.name.toLocaleLowerCase().includes(term))
    if (!visible.some(role => role.id === chosen)) chosen = ''
    list.replaceChildren(...visible.map(role => {
      const label = node('label', '', 'flint-role-choice')
      const radio = node('input')
      radio.type = 'radio'
      radio.name = 'flint-preview-role'
      radio.checked = chosen === role.id
      radio.onchange = () => {
        chosen = role.id
        launch.disabled = false
      }
      label.append(radio, node('span', role.name))
      return label
    }))
    launch.disabled = !chosen
    message.textContent = visible.length ? '' : t('No matching roles.')
  }

  async function open(event: Event) {
    if (picker.open) return
    trigger = (event as CustomEvent<HTMLElement>).detail
    work?.abort()
    const controller = new AbortController()
    work = controller
    chosen = ''
    roles = []
    search.value = ''
    search.disabled = true
    list.replaceChildren()
    launch.disabled = true
    message.textContent = t('Loading…')
    picker.showModal()
    try {
      const response = await fetch(endpoint, { headers: { Accept: 'application/json' }, cache: 'no-store', signal: controller.signal })
      if (!response.ok || !response.headers.get('content-type')?.includes('application/json')) throw new Error('preview unavailable')
      const catalog = await response.json() as { roles: Choice[] }
      if (work !== controller || !picker.open) return
      roles = catalog.roles
      search.disabled = !roles.length
      showChoices()
    } catch {
      if (work === controller && picker.open && !controller.signal.aborted) message.textContent = t('Role preview is unavailable.')
    }
  }

  search.oninput = showChoices
  launch.onclick = () => {
    if (!chosen) return
    const url = new URL(endpoint, location.origin)
    url.searchParams.set('role', chosen)
    url.searchParams.set('return_to', location.pathname + location.search + location.hash)
    location.assign(url)
  }
  picker.onclose = () => {
    work?.abort()
    if (trigger?.isConnected) trigger.focus()
  }
  document.addEventListener(openEvent, open)
  return () => {
    work?.abort()
    document.removeEventListener(openEvent, open)
    picker.remove()
  }
}
