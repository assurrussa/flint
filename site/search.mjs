// Match headings and identifiers first. An edition's plain text is requested
// once, on demand. No search request leaves the site.
function plainText(content) {
  return content
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/<\/?(?:details|summary)(?: lang="ru")?>/g, ' ')
    .replace(/^```.*$/gm, '')
    .replace(/!?\[([^\]]*)\]\([^)]+\)/g, '$1')
    .replace(/`([^`\n]+)`/g, '$1')
    .replace(/\*\*([^*\n]+)\*\*/g, '$1')
    .replace(/\|/g, ' ').replace(/\s+/g, ' ').trim()
}

export function sections(url, source, headings, chapter) {
  const lines = source.split('\n')
  // Use the documented Go import name. A package such as flintmcp need
  // not have the same name as the last segment of its import path.
  const pkg = source.match(/^Import `[^`]+` as `(\w+)`\./m)?.[1]
  const sdk = headings[0]?.text.match(/^(React|Vue) SDK exports$/)?.[1].toLowerCase()
  const parents = []
  return headings.map(({ level, id, line, text }, i) => {
    parents.length = level - 1
    const group = parents.filter(Boolean).join(' › ')
    parents.push(text)
    const content = lines.slice(line, (headings[i + 1]?.line ?? lines.length + 1) - 1).join('\n')
    const body = plainText(content)
    const entry = { url: level === 1 ? url : url + '#' + id, title: text, group, body }
    if (level === 3 && pkg) {
      entry.pkg = pkg
      // An earlier paragraph may mention the same field. Store the start
      // of its definition so the excerpt includes the actual signature.
      for (const [row, key] of content.matchAll(/^\| \[`(\w+)`\].*$/gm)) {
        const offset = body.indexOf(plainText(row))
        if (offset >= 0) (entry.members ??= {})[key.toLowerCase()] = offset
      }
    }
    if (level === 3 && sdk) entry.sdk = sdk
    // A command table defines the name. A shell example only uses it.
    if (/^\|\s*Command\s*\|/m.test(content)) {
      const names = Array.from(content.matchAll(/^\|\s*`(flint:[\w:-]+)/gm), match => match[1])
      if (names.length) entry.commands = [...new Set(names)]
    }
    if (level === 1 && chapter?.summary) {
      entry.label = chapter.title
      entry.summary = chapter.summary
    }
    return entry
  })
}

// Readers often know a feature by its name in the Russian panel. Map word
// stems to the English text, without maintaining a second index or URLs.
const vocabulary = {
  shortcut: 'клавиш', install: 'установ подключ старт постави поставь', upgrade: 'обновл обновит', settings: 'настройк', configur: 'конфиг',
  panel: 'админк панел', url: 'адрес', conflict: 'конфликт', download: 'скача', dynamic: 'динамич',
  owner: 'владель', first: 'перв', staff: 'сотрудник', login: 'вход логин',
  independent: 'независим', session: 'сесси', site: 'сайт', prefix: 'префикс',
  route: 'маршрут роут', page: 'страниц', report: 'отчет', embedded: 'встроен',
  menu: 'меню', sidebar: 'боков сайдбар', breadcrumb: 'крошк', parent: 'родительск',
  link: 'ссыл', hidden: 'скрыт', icon: 'икон значок', group: 'групп сгрупп',
  authorization: 'авторизац', permission: 'прав разрешен', access: 'доступ допуск зайти', role: 'рол',
  preview: 'просмотр посмотр предпросмотр', policy: 'политик', direct: 'прям',
  grid: 'таблиц грид', list: 'спис', row: 'строк', column: 'столбц колонк',
  filter: 'фильтр', scope: 'скоуп', action: 'действ', edit: 'редакт', trash: 'корзин',
  restore: 'восстанов вернут', delete: 'удал', standalone: 'самостоятельн автономн отдельн',
  form: 'форм', field: 'поле поля полей полям', request: 'запрос реквест',
  validat: 'валидац валидир', error: 'ошибк', handler: 'обработчик хендлер',
  dashboard: 'дашборд', widget: 'виджет', search: 'поиск', global: 'глобальн', record: 'запис',
  notification: 'уведомлен', message: 'сообщен', mail: 'почт письм', personal: 'личн персональн',
  resource: 'ресурс', model: 'модел', product: 'товар', seller: 'продав поставщик',
  relation: 'связ', order: 'заказ', draft: 'черновик', server: 'сервер', total: 'итог',
  reactive: 'реактив', publish: 'публикац опубликов', import: 'импорт', export: 'экспорт выгруз',
  queue: 'очеред', job: 'задан', workflow: 'процесс', monitor: 'монитор отслежив',
  scheduler: 'планировщик', worker: 'воркер', status: 'статус', empty: 'пуст', late: 'опаздыв задержив',
  index: 'индекс', composite: 'составн', slow: 'медлен', migration: 'миграц',
  focus: 'фокус', dialog: 'диалог',
  journal: 'журнал', invitation: 'приглаш', administrator: 'администратор',
  authentication: 'аутентификац', 'two-factor': 'двухфакторн', password: 'парол',
  client: 'клиент', component: 'компонент', module: 'модул', command: 'команд',
  manifest: 'манифест', deploy: 'депло развертыв', metadata: 'метаданн',
  remote: 'удаленн', local: 'локальн', lockfile: 'локфайл лок', upload: 'загрузк загрузи',
  sort: 'сортиров', account: 'пользовател аккаунт', appearance: 'внешн оформлен',
  button: 'кнопк', dark: 'темн', light: 'светл', version: 'верси', translation: 'перевод',
  file: 'файл', image: 'картин изображен', video: 'видео', theme: 'тема тему темы теме', language: 'язык',
  my: 'мои мой моя мое',
}
const roots = Object.entries(vocabulary).flatMap(([word, terms]) => terms.split(' ').map(stem => [stem, word]))
  // Prefer the most specific stem, e.g. удалённый (remote) over удалить (delete).
  .sort(([a], [b]) => b.length - a.length)
const common = new Set(('a an the do does i we my own how which what when why where can could will would should ' +
  'with to for on of from all one am is are and or by at in as this that into its it use using than ' +
  'have has be before after your me allow add show enable set change flint laravel go').split(' '))

function terms(phrase) {
  // Preserve literal qualified identifiers, function calls and command names.
  if (!/[\s?а-яё]/.test(phrase)) return phrase.split('.').filter(Boolean).map(term => [term])
  const words = phrase.replaceAll('ё', 'е').match(/[a-zа-я0-9_:]+/g) || []
  const found = []
  const seen = new Set()
  const push = group => {
    const key = group[0]
    if (!seen.has(key)) {
      seen.add(key)
      found.push(group)
    }
  }
  const question = words.length > 1 || phrase.endsWith('?')
  for (const word of words) {
    if (/^пост(ы|а|е|у|ом|ов|ам|ами|ах)?$/.test(word)) {
      // A prefix match also catches поставить (install) and построить (build).
      push(['post', 'пост'])
    } else if (word.startsWith('обработчик') && words.some(part => part.startsWith('очеред'))) {
      push(['worker', 'обработчик'])
    } else if (word === 'без') {
      push(['without', 'без'])
    } else if (/^[а-я]/.test(word)) {
      const match = roots.find(([stem]) => word.startsWith(stem))
      if (match) push([match[1], match[0]])
      else if (word.length > 4 && words.length === 1) push([word])
    } else {
      const term = word.replace(/^(.{2,}[^s])s$/, '$1')
      if (!question || (!common.has(word) && !common.has(term))) push([term])
    }
  }
  // A short query can consist entirely of project names, such as "Laravel Go".
  if (!found.length) {
    for (const word of words) {
      if (['flint', 'laravel', 'go'].includes(word)) push([word])
    }
  }
  return found
}

export function search(entries, query) {
  const phrase = query.trim().toLowerCase().replace(/^(\w+(?:\.\w+)*)\(\)$/, '$1')
  const groups = terms(phrase)
  if (!groups.length) return []
  const words = groups.flat()
  const cyrillic = /[а-яё]/.test(phrase)
  const sdk = phrase.match(/^(react|vue)[ .]([\w.]+)$/)
  const selector = phrase.match(/^(?:(\w+)\.)?(\w+)\.(\w+)$/)
  const hits = []
  for (const entry of entries) {
    const title = entry.title.toLowerCase()
    const group = entry.group.toLowerCase()
    const label = entry.label?.toLowerCase()
    const summary = entry.summary?.toLowerCase()
    const body = entry.body.toLowerCase()
    const name = group.split(' › ')[0] + '.' + title
    const member = selector && entry.members && selector[2] === title &&
      (!selector[1] || selector[1] === entry.pkg) && Object.hasOwn(entry.members, selector[3])
    let score = 0
    // A qualified Go declaration wins over an identically named SDK
    // subpath (form.Form). With a client name, prefer that SDK instead.
    if (entry.pkg && entry.pkg + '.' + title === phrase) score = 180
    else if (member || (sdk && sdk[1] === entry.sdk && sdk[2] === title)) score = 150
    else if (sdk && sdk[1] === entry.sdk && title.endsWith('.' + sdk[2])) score = 140
    else if (title === phrase || name === phrase || entry.commands?.includes(phrase)) score = 100
    else if (label === phrase) score = 80
    else if (label?.split(' ').includes(phrase) || (phrase.length > 3 && title.includes(phrase))) score = 35
    const exact = score >= 100
    let matches = 0
    let specific = false
    for (const aliases of groups) {
      const has = text => text && aliases.some(alias => text.includes(alias))
      const weight = has(title) || has(label) ? 8 : has(summary) ? 6
        : has(body) ? 3 : has(group) ? 1 : 0
      if (weight) matches++
      if (weight > 1) specific = true
      score += weight
    }
    // Require both terms in a short query. Longer questions can match partially.
    // A package or chapter name alone should not return every child heading.
    if (!exact && (!specific || matches < Math.min(2, groups.length))) continue
    if (matches === groups.length) score += 5
    if (body.includes(phrase) || summary?.includes(phrase)) score += 6
    if (cyrillic && entry.url.startsWith('/ru/')) score += 4
    if (!group) score += 2
    hits.push({ entry, score, memberOffset: member ? entry.members[selector[3]] : undefined })
  }
  return hits.sort((a, b) => b.score - a.score).slice(0, 16).map(({ entry, memberOffset }) => {
    const summary = entry.summary?.toLowerCase()
    const text = summary && (!entry.body || words.some(word => summary.includes(word))) ? entry.summary : entry.body
    const lower = text.toLowerCase()
    const offset = Math.min(...words.map(w => lower.indexOf(w)).filter(i => i >= 0))
    const start = memberOffset ?? (text === entry.body && Number.isFinite(offset) && offset > 42
      ? text.lastIndexOf(' ', offset - 30) + 1 : 0)
    const end = start + 175
    const excerpt = (start ? '…' : '') + text.slice(start, end) + (text.length > end ? '…' : '')
    return { ...entry, excerpt, words: memberOffset !== undefined ? [selector[3]] : words }
  })
}
