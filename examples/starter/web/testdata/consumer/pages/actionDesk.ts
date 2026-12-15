export interface DeskRow {
  id: string
  subject?: string
  total?: string | number
  state: string
  closed?: boolean
}

export interface DeskData<T> {
  rows: DeskRow[]
  action: T | null
  url: string
  refreshUrl: string
  filter: string
  descending: boolean
  page: number
  hasNext: boolean
}

const captions: Record<string, [string, string]> = {
  inbox: ['Inbox', 'Входящие'], support: ['Support', 'Поддержка'], billing: ['Billing', 'Оплата'],
  draft: ['Draft', 'Черновик'], confirmed: ['Confirmed', 'Подтверждён'], processing: ['Processing', 'В обработке'],
  cancelled: ['Cancelled', 'Отменён'], completed: ['Completed', 'Выполнен'],
}

export function deskLabels(tickets: boolean, locale?: string) {
  const ru = locale === 'ru'
  const status = (key: string) => captions[key]?.[ru ? 1 : 0] ?? key
  const money = new Intl.NumberFormat(ru ? 'ru-RU' : 'en-US', { style: 'currency', currency: 'RUB' })
  const filters = tickets ? ['inbox', 'support', 'billing'] : ['draft', 'confirmed', 'processing', 'completed', 'cancelled']
  return {
    filter: tickets ? (ru ? 'Очередь' : 'Queue') : (ru ? 'Статус' : 'Status'),
    items: filters.map(key => ({ key, text: status(key) })),
    description: (row: DeskRow) => row.subject ?? money.format(Number(row.total) / 100),
    state: (row: DeskRow) => row.closed ? (ru ? 'Закрыто' : 'Closed') : status(row.state),
    all: ru ? 'Все' : 'All', apply: ru ? 'Применить' : 'Apply', sort: ru ? 'Сортировка' : 'Sort',
    oldest: ru ? 'Сначала старые' : 'Oldest first', newest: ru ? 'Сначала новые' : 'Newest first',
    selectAll: ru ? 'Выбрать все на странице' : 'Select all on this page',
    select: ru ? 'Выбрать' : 'Select', action: ru ? 'Действие' : 'Action',
    item: tickets ? (ru ? 'Обращение' : 'Ticket') : (ru ? 'Заказ' : 'Order'),
    empty: ru ? 'Нет записей' : 'No records', previous: ru ? 'Назад' : 'Previous',
    next: ru ? 'Далее' : 'Next', page: ru ? 'Страница' : 'Page',
  }
}

export function deskLink(data: DeskData<unknown>, page: number) {
  const params = new URLSearchParams({ filter: data.filter, sort: data.descending ? 'desc' : 'asc', page: String(page) })
  return data.url + '?' + params
}

// Only records still on this page remain selected for review.
export function remainingSelection(reason: string, ids: string[], rows: DeskRow[]) {
  return reason === 'success' ? [] : ids.filter(id => rows.some(row => row.id === id))
}
