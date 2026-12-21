import { galleryRussian } from './galleryLocale.ts'
import { reviewRussian } from './reviewLocale.ts'
import { historyRussian } from './historyLocale.ts'
import { accountRussian } from './accountLocale.ts'
import { formRussian } from './formLocale.ts'
import { gridRussian } from './gridLocale.ts'
import { panelURL } from './panelPath.ts'
import type { Router } from '@inertiajs/core'

import type { FailureDetails, Localized, ShellProps } from './contracts.ts'
import { notifyServer, readNotification } from './feedback.ts'
import { rejectionNotice, requestJSON } from './request.ts'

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

const russian: Record<string, string> = {
  'Analytics': 'Аналитика',
  'Analytics connections': 'Подключения аналитики',
  'Site': 'Сайт',
  'Connect Google': 'Подключить Google',
  'Change connection': 'Сменить подключение',
  'Google redirect URI': 'Адрес возврата для Google',
  'Google property': 'Ресурс Google',
  'Choose a property': 'Выберите ресурс',
  'Use this property': 'Подключить ресурс',
  'Disconnect': 'Отключить',
  'Revoke Google access': 'Отозвать доступ в Google',
  'Revoking access may affect other Google connections for this account.': 'При отзыве могут отключиться другие источники Google этого аккаунта.',
  'Google connection cancelled': 'Подключение Google отменено',
  'Google connection failed. Try again.': 'Не удалось подключить Google. Попробуйте ещё раз.',
  'Disconnected locally. Check access in your Google account.': 'Подключение отключено в панели. Проверьте доступ в аккаунте Google.',
  'No matching properties are available': 'Доступных ресурсов нет',
  'This source is disconnected': 'Источник отключён',
  'Google access expired. Reconnect to resume collection.': 'Доступ к Google истёк. Подключитесь ещё раз для обновления отчётов.',
  'Clicks': 'Клики',
  'Impressions': 'Показы',
  'CTR': 'CTR',
  'Average position': 'Средняя позиция',
  'All queries': 'Все запросы',
  'Search queries': 'Поисковые запросы',
  'Query': 'Запрос',
  'Period': 'Период',
  'Last {days} days': 'Последние {days} дней',
  'Last sync {time}': 'Последнее обновление {time}',
  'Waiting for the first report': 'Ожидаем первый отчёт',
  'Up to date': 'Данные актуальны',
  'Showing an older report': 'Показан прошлый отчёт',
  'No activity for this period': 'За этот период нет активности',
  'Could not update the report': 'Не удалось обновить отчёт',
  'Active users': 'Активные пользователи',
  'Views': 'Просмотры',
  'Sessions': 'Сеансы',
  'Top pages': 'Популярные страницы',
  'Session sources': 'Источники сеансов',
  'Referring pages': 'Страницы переходов',
  'Events': 'События',
  'Event count': 'Число событий',
  'Countries': 'Страны',
  'Browsers': 'Браузеры',
  'Operating systems': 'Операционные системы',
  'No data': 'Нет данных',
  ...galleryRussian,
  ...reviewRussian,
  ...historyRussian,
  ...accountRussian,
  ...formRussian,
  ...gridRussian,
  'Quick links and preferences': 'Быстрые ссылки и настройки',
  'MCP keys': 'Ключи MCP',
  'MCP clients': 'Клиенты MCP',
  'MCP server URL': 'Адрес сервера MCP',
  'MCP client': 'Клиент MCP',
  'Grant access': 'Предоставить доступ',
  'Access granted': 'Доступ открыт',
  'Access expired': 'Срок доступа истёк',
  'Access revoked': 'Доступ отозван',
  'Invalid grant': 'Разрешение недействительно',
  'Revoke access': 'Отозвать доступ',
  'Revoke access for “{name}” on all devices?': 'Отозвать доступ для «{name}» на всех устройствах?',
  'Access revoked on all devices.': 'Доступ отозван на всех устройствах.',
  'Access granted. Sign in from your MCP client.': 'Доступ открыт. Теперь войдите через клиент MCP.',
  'This replaces any previous access for this client on all devices.': 'Новое разрешение заменит прежнее на всех устройствах этого клиента.',
  'Your account cannot grant new access.': 'Ваша учётная запись не может выдавать новые разрешения.',
  'Grant access on the first page.': 'Выдать разрешение можно на первой странице.',
  'Grant access for 30 days. You must approve each proposed change in Flint.': 'Доступ действует 30 дней. Каждое предложение требует вашего подтверждения во Flint.',
  'No MCP clients have been granted access yet.': 'Вы ещё не предоставляли доступ клиентам MCP.',
  'Granted {time}': 'Доступ открыт {time}',
  'Last used {time}': 'Последнее обращение {time}',
  'Never used': 'Обращений пока нет',
  'Could not verify the result. Reload the client list before trying again.': 'Не удалось подтвердить результат. Перед повторной попыткой обновите список клиентов.',
  'MCP proposals': 'Предложения MCP',
  'Keys allow reading for 30 days. You can also let an assistant suggest changes for your approval.': 'Ключ даёт доступ на чтение на 30 дней. Можно также разрешить ассистенту предлагать изменения. Применить их сможете только вы.',
  'Allow creation proposals for {resource} ({fields})': 'Разрешить предлагать создание записей в {resource} ({fields})',
  'Allow update proposals for {resource} ({fields})': 'Разрешить предлагать изменения в {resource} ({fields})',
  'Select {resources} to allow creation proposals.': 'Чтобы разрешить предложения о создании записей, выберите {resources}.',
  'Creation proposals': 'Предложения о создании',
  'Update proposals': 'Предложения об изменении',
  'Review proposal': 'Проверка предложения',
  'No proposals yet.': 'Предложений пока нет.',
  'Create record': 'Создание записи',
  'Update record': 'Изменение записи',
  'MCP key · {name}': 'Ключ MCP · {name}',
  'MCP client · {name}': 'Клиент MCP · {name}',
  'Applied': 'Применено',
  'Rejected': 'Отклонено',
  'Out of date': 'Устарело',
  'Proposal expired': 'Время подтверждения истекло',
  'Reject': 'Отклонить',
  'Proposed value': 'Станет',
  'Time left · {time}': 'Осталось · {time}',
  'Loading proposal…': 'Загружаем предложение…',
  'Could not load the proposal. Refresh to check its status.': 'Не удалось загрузить предложение. Обновите страницу, чтобы проверить статус.',
  'No decision was confirmed. Review the proposal again.': 'Решение не подтверждено. Проверьте предложение ещё раз.',
  'Ask your assistant for a new proposal.': 'Попросите ассистента подготовить новое предложение.',
  'Enter the amount in kopecks.': 'Введите сумму в копейках.',
  'Enter the amount in minor units of {currency}.': 'Введите сумму в минимальных единицах валюты {currency}.',
  'New keys are unavailable for your account.': 'Вашей учётной записи недоступен выпуск новых ключей.',
  'Create new keys on the first page.': 'Новые ключи можно создать на первой странице.',
  'Too many attempts. Try again later.': 'Слишком много попыток. Попробуйте позже.',
  'Access has changed. Reload the page.': 'Права доступа изменились. Обновите страницу.',
  'Check your details and try again.': 'Проверьте данные и повторите попытку.',
  'Sort fields': 'Поля сортировки',
  'Give an AI assistant read-only access to selected resources for 30 days.': 'Разрешите ИИ-ассистенту читать выбранные ресурсы в течение 30 дней.',
  'Create key': 'Создать ключ',
  'Key name': 'Название ключа',
  'List fields': 'Поля списка',
  'Record fields': 'Поля карточки',
  'Current password': 'Текущий пароль',
  'Send verification code': 'Отправить код подтверждения',
  'Check your email for a verification code.': 'Проверьте почту. Мы отправили код подтверждения.',
  'Select at least one resource.': 'Выберите хотя бы один ресурс.',
  'Save your key now': 'Сохраните ключ сейчас',
  'You can only see this key once. Store it in your MCP client’s secret manager.': 'Ключ показывается один раз. Сохраните его в хранилище секретов MCP-клиента.',
  'Set {variable} for the process that runs {command}.': 'Задайте переменную {variable} для процесса, который запускает {command}.',
  'Copy key': 'Скопировать ключ',
  'Key copied.': 'Ключ скопирован.',
  'Select and copy the key manually.': 'Выделите и скопируйте ключ вручную.',
  'Revoke': 'Отозвать',
  'Revoke key': 'Отозвать ключ',
  'Revoke “{name}” permanently? Clients will need a new key.': 'Навсегда отозвать ключ «{name}»? Клиентам понадобится новый ключ.',
  'Key revoked.': 'Ключ отозван.',
  'No MCP keys yet.': 'Ключей MCP пока нет.',
  'Active key': 'Действует',
  'Access suspended': 'Доступ приостановлен',
  'Could not verify access': 'Не удалось проверить доступ',
  'Key expired': 'Срок истёк',
  'Key revoked': 'Отозван',
  'Key invalid': 'Недействителен',
  'Issued {time}': 'Создан {time}',
  'Expires {time}': 'Истекает {time}',
  'Could not verify the result. Reload the key list before trying again.': 'Не удалось подтвердить результат. Перед повторной попыткой обновите список ключей.',
  'Audit log': 'Журнал аудита',
  'Export': 'Экспорт',
  'My operations': 'Мои операции',
  'No operations yet.': 'Операций пока нет.',
  'New results in My operations.': 'В разделе «Мои операции» появились новые результаты.',
  'Queued. Follow progress in My operations.': 'Задание в очереди. Следите за выполнением в разделе «Мои операции».',
  'Queue {format}': 'Выполнить в фоне · {format}',
  'Download {format}': 'Скачать {format}',
  'Queued': 'В очереди',
  'Queuing…': 'Ставим задание в очередь…',
  'Expired': 'Срок хранения истёк',
  'Finalizing import': 'Завершаем импорт',
  'Checking import result': 'Проверяем результат импорта',
  'The status will update automatically.': 'Статус обновится автоматически.',
  'Import applied': 'Импорт применён',
  'The report has expired.': 'Срок хранения отчёта истёк.',
  'The report is unavailable.': 'Отчёт недоступен.',
  'Processed one row': 'Обработана одна строка',
  'Processed {count} rows': 'Обработано строк · {count}',
  '{processed} of {total}': '{processed} из {total}',
  'Available until {time}': 'Доступно до {time}',
  'Mark as read': 'Отметить прочитанным',
  'Remove from history': 'Убрать из истории',
  'Could not remove the operation from history.': 'Не удалось убрать операцию из истории.',
  'Unread results · {count}': 'Непрочитанные результаты · {count}',
  'Active operations · {count}': 'Активные операции · {count}',
  'Could not refresh operations.': 'Не удалось обновить список операций.',
  'Could not mark the operation as read.': 'Не удалось отметить операцию прочитанной.',
  'The operation may be queued. Retry or check My operations.': 'Задание могло попасть в очередь. Повторите запрос или проверьте раздел «Мои операции».',
  'Could not queue the operation. Retry the request.': 'Не удалось поставить задание в очередь. Повторите запрос.',
  'The selection has changed. Run a new export.': 'Выборка изменилась. Выполните экспорт ещё раз.',
  'Narrow your filters and run the export again.': 'Уточните фильтры и повторите экспорт.',
  'Check the file and preview it again.': 'Проверьте файл и повторите предпросмотр.',
  'Preview in background': 'Предпросмотр в фоне',
  'Review preview': 'Открыть предпросмотр',
  'View report': 'Открыть отчёт',
  'Confirm before {time}': 'Подтвердите до {time}',
  'The import was not applied.': 'Импорт не применён.',
  'Could not load the import report.': 'Не удалось загрузить отчёт об импорте.',
  'Skipped {count}': 'Пропущено {count}',
  'Configure columns': 'Настроить столбцы',
  'Export columns': 'Столбцы экспорта',
  'Select records': 'Выбрать записи',
  'Export selected records': 'Экспорт выбранных записей',
  'Selected {count} of {limit}': 'Выбрано {count} из {limit}',
  'Select all loaded records': 'Выбрать все загруженные записи',
  'Columns ({count})': 'Столбцы ({count})',
  'Move {name} up': 'Переместить «{name}» вверх',
  'Move {name} down': 'Переместить «{name}» вниз',
  'As in table': 'Как в таблице',
  'Defaults': 'По умолчанию',
  'Select at least one column.': 'Выберите хотя бы один столбец.',
  'Exit': 'Выйти',
  'Select up to {limit} records.': 'Можно выбрать не более {limit} записей.',
  'Exported {rows} of {total}. Skipped {skipped}.': 'Выгружено {rows} из {total}. Пропущено {skipped}.',
  'Exported {rows} of {total}.': 'Выгружено {rows} из {total}.',
  'No records are available. Refresh your selection.': 'Нет доступных записей, обновите выбор.',
  'Could not download the file.': 'Не удалось скачать файл.',
  'Import': 'Импорт',
  'Import preview': 'Предпросмотр импорта',
  'Review the file before applying changes.': 'Перед применением изменений проверьте файл.',
  'Apply import?': 'Применить импорт?',
  'Apply import': 'Применить импорт',
  'Entire file · Create {create} · Update {update}': 'Весь файл · Создать {create} · Обновить {update}',
  'Applying import…': 'Применяем импорт…',
  'Preview the file again before applying it.': 'Перед импортом проверьте файл ещё раз.',
  'A matching record changed. Preview the file again.': 'Найденная запись изменилась. Проверьте файл ещё раз.',
  'A product with this SKU already exists for this seller.': 'У этого продавца уже есть товар с таким SKU.',
  'A product with this name already exists.': 'Товар с таким названием уже существует.',
  'A seller with this name already exists.': 'Продавец с таким названием уже существует.',
  'A seller with this slug already exists.': 'Продавец с таким адресом уже существует.',
  'Enter a seller name of at most 255 characters.': 'Введите название продавца длиной до 255 символов.',
  'Enter a slug of at most 255 characters.': 'Введите адрес длиной до 255 символов.',
  'The import result is unknown. Retry this request to check the result.': 'Не удалось получить результат импорта. Повторите запрос, чтобы проверить результат.',
  'Import report': 'Отчёт об импорте',
  'Import results': 'Результаты импорта',
  'Created': 'Создано',
  'Updated': 'Обновлено',
  'Unchanged': 'Без изменений',
  'Not applied': 'Не применено',
  'Page {page} of {pages}': 'Страница {page} из {pages}',
  'Choose a file': 'Выберите файл',
  '{size} MiB': '{size} МиБ',
  'Preview only. No records will change.': 'Предпросмотр не изменит записи.',
  'Match columns': 'Сопоставьте столбцы',
  'Too few columns. Choose a file with at least {count} columns.': 'Недостаточно столбцов. Выберите файл, в котором их не меньше {count}.',
  'Choose a different column for each field.': 'Выберите отдельный столбец для каждого поля.',
  'Choose column': 'Выберите столбец',
  'Example: {value}': 'Пример: {value}',
  'Checking file…': 'Проверяем файл…',
  'Preview rows': 'Предпросмотр строк',
  'Only rows with issues': 'Только строки с ошибками и конфликтами',
  'Showing the first {count} of {total} rows.': 'Показаны первые {count} строк из {total}.',
  'Row': 'Строка',
  'Update': 'Обновить',
  'Conflict': 'Конфликт',
  'Invalid': 'Ошибка',
  'No issues in these preview rows.': 'В показанных строках нет ошибок и конфликтов.',
  'Row errors': 'Ошибки в строках',
  'Showing the first {count} errors.': 'Показаны первые {count} ошибок.',
  'Could not load the import preview.': 'Не удалось загрузить предпросмотр импорта.',
  'Choose a supported file format.': 'Выберите файл поддерживаемого формата.',
  'The import exceeds the configured limits.': 'Файл превышает ограничения импорта.',
  'Check the submitted values.': 'Проверьте значения в строке.',
  'This field is required.': 'Это поле обязательно.',
  'This field cannot be written.': 'Это поле нельзя изменить.',
  'Provide a valid integer value.': 'Укажите целое число.',
  'Provide a valid boolean value.': 'Укажите true или false.',
  'Provide a valid date value.': 'Укажите корректную дату.',
  'Provide a valid datetime value.': 'Укажите корректные дату и время.',
  'Provide a valid decimal value.': 'Укажите десятичное число.',
  'Provide a valid float value.': 'Укажите число.',
  'Provide a valid json value.': 'Укажите корректный JSON.',
  'JSON value exceeds the size limit.': 'Размер JSON превышает допустимый предел.',
  'Provide a valid JSON value within the nesting limit.': 'Укажите корректный JSON в пределах допустимой вложенности.',
  'From': 'От',
  'To': 'До',
  'All matching records': 'Все записи по фильтрам',
  'History': 'История',
  'Date and time': 'Дата и время',
  'From date (UTC)': 'С даты (UTC)',
  'Through date (UTC)': 'По дату включительно (UTC)',
  'Enter an actor as namespace/ID.': 'Укажите инициатора в формате пространство имён/ID.',
  'The end date must be on or after the start date.': 'Конечная дата не может быть раньше начальной.',
  'Admin panel': 'Админка',
  'Command line': 'Командная строка',
  'Denied': 'Отказано',
  'Actor': 'Инициатор',
  'Source': 'Источник',
  'Record': 'Запись',
  'Record ID': 'ID записи',
  'Resource': 'Ресурс',
  'Group ID': 'ID группы',
  'Event': 'Событие',
  'Action': 'Действие',
  'Outcome': 'Результат',
  'No events found.': 'Событий нет.',
  'Record created': 'Запись создана',
  'Record updated': 'Запись изменена',
  'Moved to trash': 'Запись в корзине',
  'Record deleted': 'Запись удалена',
  'Record restored': 'Запись восстановлена',
  'Record viewed': 'Просмотр записи',
  'Record attached': 'Запись привязана',
  'Record detached': 'Связь удалена',
  'Version restored': 'Версия восстановлена',
  'Version restored from #{number}': 'Восстановлено из версии №{number}',
  'Version {number}': 'Версия {number}',
  'Version comparison': 'Сравнение версий',
  'Compare': 'Сравнить',
  'Before': 'Было',
  'After': 'Стало',
  'No differences.': 'Различий нет.',
  'Restore preview': 'Предпросмотр восстановления',
  'Preview restoration': 'Посмотреть изменения перед восстановлением',
  'No fields are available to restore.': 'Нет полей для восстановления.',
  'Select fields to save as a new version.': 'Выберите поля для сохранения в новой версии.',
  'Restore selected fields': 'Восстановить выбранные поля',
  'Restoring fields…': 'Восстанавливаем поля…',
  'Selected fields restored.': 'Выбранные поля восстановлены.',
  'Could not load record history.': 'Не удалось загрузить историю записи.',
  'The record changed. Review the new version before restoring.': 'Запись изменилась. Проверьте новую версию перед восстановлением.',
  'The selected fields could not be restored.': 'Не удалось восстановить выбранные поля.',
  'Could not confirm restoration. Review the current version.': 'Не удалось подтвердить восстановление. Проверьте текущую версию.',
  'Draft': 'Черновик',
  'Saved value': 'Сохранённое значение',
  'Contact details': 'Контактные данные',
  'Delivery instructions': 'Указания по доставке',
  'Reception': 'Приёмная',
  'Main entrance': 'Главный вход',
  'Reload': 'Загрузить заново',
  'Simulate conflict': 'Смоделировать конфликт',
  'Keep my draft': 'Оставить черновик',
  'Journal database': 'База журнала',
  'New quantity': 'Новое количество',
  'Stock adjustment': 'Изменение остатка',
  'The data changed. Preview the change again.': 'Данные изменились. Повторите предпросмотр.',
  'Sample table updated.': 'Демонстрационная таблица обновлена.',
  'Enter a quantity from 1 to 100.': 'Введите количество от 1 до 100.',
  'Confirm stock adjustment': 'Подтверждение изменения остатка',
  'Apply change': 'Применить изменение',
  'Preview change': 'Предпросмотр изменения',
  'Table state': 'Состояние таблицы',
  'Records': 'Записи',
  'Empty table': 'Пустая таблица',
  'Server error': 'Ошибка сервера',
  'View details': 'Смотреть подробности',
  'Product details': 'Сведения о товаре',
  'Could not load the sample table.': 'Не удалось загрузить демонстрационную таблицу.',
  'Fill group': 'Группа для заполнения',
  'All groups': 'Все группы',
  'Component gallery': 'Галерея компонентов',
  'In stock': 'В наличии',
  'Product': 'Товар',
  'Desk lamp': 'Настольная лампа',
  'Notebook': 'Блокнот',
  'Desk mat': 'Коврик для стола',
  'Controls': 'Элементы управления',
  'Reset': 'Сбросить',
  'This is a sample notification.': 'Пример уведомления.',
  'Reset the example?': 'Сбросить пример?',
  'Your changes on this page will be cleared.': 'Изменения на этой странице будут сброшены.',
  'Save table layout': 'Сохранить вид таблицы',
  'Table layout saved.': 'Вид таблицы сохранён.',
  'Could not save table layout.': 'Не удалось сохранить вид таблицы.',
  'Only the table layout can be saved.': 'Сохранить можно только вид таблицы.',
  'Changes to the examples stay on this page.': 'Изменения в примерах видны только на этой странице.',
  'Show notification': 'Показать уведомление',
  'Reset example': 'Сбросить пример',
  'Disabled': 'Отключено',
  'Data table': 'Таблица данных',
  'Formatted text': 'Форматированный текст',
  'My display': 'Мой интерфейс',
  'Project default': 'Как в проекте',
  'Use project defaults': 'Вернуть настройки проекта',
  'Small': 'Мелкий',
  'Large': 'Крупный',
  'System font': 'Системный',
  'Humanist': 'Гуманистический',
  'Classic serif': 'С засечками',
  'Monospace': 'Моноширинный',
  'Square': 'Прямые',
  'Soft': 'Мягкие',
  'Rounded': 'Скруглённые',
  'Text size': 'Размер текста',
  'Interface density': 'Плотность интерфейса',
  'Typeface': 'Шрифт',
  'Corner style': 'Углы',
  'Sidebar background': 'Фон бокового меню',
  'Header background': 'Фон шапки',
  'Flint default': 'Базовый Flint',
  'Compact graphite': 'Компактный графит',
  'Ocean breeze': 'Морской бриз',
  'Interface style': 'Стиль интерфейса',
  'Intensity': 'Интенсивность',
  'Default': 'По умолчанию',
  'Favorites': 'Избранное',
  'Pin {label}': 'Закрепить «{label}»',
  'Unpin {label}': 'Открепить «{label}»',
  'Keyboard shortcuts': 'Горячие клавиши',
  'Search pages and records': 'Поиск разделов и записей',
  'Record search unavailable.': 'Поиск записей недоступен.',
  'Searching records…': 'Ищем записи…',
  'No matching pages or records.': 'Подходящих страниц и записей нет.',
  'Arrange widgets': 'Настроить виджеты',
  'Width': 'Ширина',
  'Widths apply on wide screens.': 'Выбранная ширина применяется на широких экранах.',
  'Auto ({span}/12)': 'Авто ({span}/12)',
  '{title}, position {position} of {total}.': '{title}, позиция {position} из {total}.',
  'Reset widgets': 'Сбросить виджеты',
  'Unable to load widget.': 'Не удалось загрузить виджет.',
  'No data yet.': 'Пока нет данных.',
  'Customize view': 'Настроить вид',
  'Original view': 'Исходный вид',
  'Saved views': 'Сохранённые виды',
  'Modified view': 'Вид изменён',
  'View name': 'Название вида',
  'Save as new': 'Сохранить как новый',
  'Make default': 'Сделать основным',
  'Rename': 'Переименовать',
  'Update view': 'Обновить вид',
  'Delete view': 'Удалить вид',
  'Confirm deletion': 'Подтвердить удаление',
  'Done': 'Готово',
  'Reset layout': 'Сбросить расположение',
  'Save columns, filters, search and sort together.': 'Сохраните колонки, фильтры, поиск и сортировку вместе.',
  'Density': 'Плотность',
  'Use interface density': 'Как в интерфейсе',
  'Compact': 'Компактная',
  'Standard': 'Стандартная',
  'Spacious': 'Просторная',
  'Sticky header': 'Закрепить заголовок',
  'Columns': 'Колонки',
  'Move up': 'Переместить выше',
  'Move down': 'Переместить ниже',
  'Pin column': 'Закрепить колонку',
  'Left': 'Слева',
  'Right': 'Справа',
  'Unpinned': 'Не закреплять',
  'Width in pixels': 'Ширина в пикселях',
  'Auto': 'Авто',
  'Resize {name}': 'Изменить ширину колонки «{name}»',
  'Selected records': 'Выбранные записи',
  '{action} {count} of {total}': '{action} {count} из {total}',
  'Run this action?': 'Выполнить действие?',
  'Records to update: {count} of {total}': 'Будут изменены записи: {count} из {total}',
  'Show {count} more': 'Показать ещё {count}',
  'Unavailable: {count}': 'Недоступно: {count}',
  'The selection changed.': 'Выбор изменился.',
  'No changes were made. Review the updated selection before confirming.': 'Операция отменена. Проверьте обновлённый список перед подтверждением.',
  'Previously selected: {count}': 'Было выбрано: {count}',
  'Available now: {count}': 'Сейчас доступно: {count}',
  'Refresh list': 'Обновить список',
  'Refresh the list before continuing.': 'Перед продолжением обновите список.',
  'Refresh the list to review the changed selection.': 'Обновите список, чтобы проверить изменившийся выбор.',
  'Selected: {count}': 'Выбрано записей — {count}',
  'Records affected: {count}': 'Записей для изменения — {count}',
  'Confirm': 'Подтвердить',
  'These settings changed elsewhere. Reload to review them.': 'Настройки изменились в другом окне. Обновите страницу, чтобы увидеть изменения.',
  'Could not save settings.': 'Не удалось сохранить настройки.',
  'Choose a unique name of up to 80 characters.': 'Укажите уникальное название до 80 символов.',
  'You can save up to 32 views.': 'Можно сохранить до 32 представлений.',
  'Theme accent': 'По теме',
  'Custom color': 'Свой цвет',
  'Using the {palette} palette': 'Используется палитра {palette}',
  'Using the accent for this mode': 'Используется акцент этого режима',
  'Applies to both modes': 'Для обеих тем',
  'Form sections': 'Разделы формы',
  'General': 'Основное',
  'Add item': 'Добавить позицию',
  'Remove item': 'Удалить позицию',
  'Add at least 1 item(s).': 'Добавьте хотя бы одну позицию.',
  'Check the number of items.': 'Проверьте количество позиций.',
  'Retry': 'Повторить',
  'Could not update the preview.': 'Не удалось обновить предварительный расчёт.',
  'Reopen the record to edit the latest version.': 'Закройте запись и откройте её снова для редактирования последней версии.',
  'Reopen the record before saving.': 'Перед сохранением откройте запись заново.',
  'Select an available option.': 'Выберите доступный вариант.',
  'Quantity must be between 1 and 10,000.': 'Укажите количество от 1 до 10 000.',
  'Enter a price from 0 to 1,000,000,000 kopecks.': 'Введите цену от 0 до 1 000 000 000 копеек.',
  'Add record': 'Добавить запись',
  'Attach': 'Привязать',
  'Detach': 'Отвязать',
  'Attach records': 'Привязать записи',
  'Select up to {count} records at a time.': 'За один раз можно выбрать до {count} записей.',
  'Detach record {id}?': 'Отвязать запись {id}?',
  'The record itself will be kept.': 'Сама запись сохранится.',
  'Save this record first to manage related records.': 'Сначала сохраните запись, чтобы работать со связями.',
  'Save and continue editing': 'Сохранить и продолжить редактирование',
  'Changes here are saved immediately, even if you cancel the main form.': 'Изменения здесь сохраняются сразу и останутся после отмены основной формы.',
  'Could not load related records.': 'Не удалось загрузить связанные записи.',
  'Reload records': 'Загрузить заново',
  'Loading records…': 'Загружаем записи…',
  'Errors in this section': 'В этом разделе есть ошибки',
  "Recover invitation workflows": "Восстановление запусков приглашений",
  "Recover workflow start": "Восстановить запуск",
  "No invitation workflows are available for recovery.": "Нет запусков приглашений, доступных для восстановления.",
  "Invitation workflow recovery requested.": "Запрошено восстановление запуска приглашения.",
  "Invite an administrator": "Пригласить администратора",
  "Enter a valid email address.": "Введите корректный адрес электронной почты.",
  "This address already has an account or pending invitation.": "Для этого адреса уже есть учётная запись или действующее приглашение.",
  "Invitation saved for email delivery.": "Приглашение сохранено для отправки по почте.",
  "Invitations expire after 24 hours. Roles can be assigned after acceptance.": "Приглашение действует 24 часа. Роли можно назначить после принятия приглашения.",
  "Resend an invitation": "Повторная отправка приглашения",
  "Resend invitation email": "Отправить письмо повторно",
  "Pending invitations could not be loaded.": "Не удалось загрузить действующие приглашения.",
  "No invitations are available to resend.": "Нет приглашений, доступных для повторной отправки.",
  "The previous invitation email is still in progress or was sent recently.": "Предыдущее письмо ещё отправляется или было отправлено недавно.",
  "This invitation can no longer be resent.": "Это приглашение больше нельзя отправить повторно.",
  "Invitation email queued again without changing its expiry.": "Письмо снова поставлено в очередь. Срок приглашения не изменился.",
  "Send invitation": "Отправить приглашение",
  "Back to settings": "Назад к настройкам",
  "Back to administrators": "Назад к администраторам",
  "Back to dashboard": "На главную",
  "This invitation is no longer available for recovery.": "Это приглашение больше нельзя восстановить.",
  'Queues': 'Очереди',
  'Queue': 'Очередь',
  'Queue snapshots': 'Состояние очередей',
  'Backend': 'Бэкенд',
  'Ready': 'Готовы',
  'Active / reserved': 'В работе / зарезервировано',
  'Oldest ready job': 'Самая ранняя готовая задача',
  'Dispatched at': 'Поставлена в очередь',
  'Eligible since': 'Готова к запуску с',
  'Unavailable': 'Недоступно',
  'No ready jobs': 'Нет готовых задач',
  'Queue depths at page load.': 'Состояние очередей на момент открытия страницы.',
  'Pending': 'Ожидает',
  'Delayed': 'Отложено',
  'Reserved': 'Зарезервировано',
  'Task': 'Задача',
  'Job ID': 'ID задачи',
  'Queued tasks': 'Задачи очереди',
  'Eligible from': 'Готова к запуску с',
  'No queued tasks': 'Задач нет',
  'Workflow wake-up': 'Пробуждение сценария',
  'Application task': 'Задача приложения',
  'Workflow status unavailable': 'Состояние сценария недоступно',
  'The workflow has finished; this wake-up does no work.': 'Сценарий завершён. Задача не выполнит новых действий.',
  'Remove queued wake-up': 'Удалить пробуждение',
  'Remove this queued wake-up? The completed workflow and its history will be kept.': 'Удалить это пробуждение из очереди? Завершённый сценарий и его история сохранятся.',
  'The task has changed. Nothing was removed.': 'Задача уже изменилась. Ничего не удалено.',
  'Could not verify the result. Refreshing the queue.': 'Не удалось подтвердить результат. Обновляем очередь.',
  'Oldest pending dispatch': 'Постановка в очередь старейшей готовой задачи',
  'Driver does not report queue sizes': 'Драйвер не сообщает размер очереди',
  'Queue status unavailable': 'Состояние очереди недоступно',
  'Workflows': 'Сценарии',
  'Workflow': 'Сценарий',
  'Workflow summary': 'Статистика сценариев',
  'Total': 'Всего',
  'Current status of runs started in the last 24 hours': 'Текущий статус запусков за последние 24 часа',
  'Current status of runs started in the last 7 days': 'Текущий статус запусков за последние 7 дней',
  'Last 24 hours': 'Последние 24 часа',
  'Last 7 days': 'Последние 7 дней',
  'Latest 50 runs': 'Последние 50 запусков',
  'Status': 'Статус',
  'Started': 'Запуск',
  'Next wake': 'Следующее пробуждение',
  'No runs yet': 'Запусков пока нет',
  'Steps': 'Шаги',
  'Step': 'Шаг',
  'Attempts': 'Попытки',
  'Details': 'Подробности',
  'No steps yet': 'Шагов пока нет',
  'All workflows': 'Все сценарии',
  'Run ID': 'ID запуска',
  'Back to run': 'К запуску',
  'Diagnostics': 'Диагностика',
  'Previous attempt failed': 'Предыдущая попытка завершилась ошибкой',
  'Error occurred': 'Произошла ошибка',
  'Waiting': 'Ожидание',
  'Running': 'Выполняется',
  'Completed': 'Завершён',
  'Failed': 'Ошибка',
  'Cancelled': 'Отменён',
  'Unknown status': 'Неизвестный статус',
  'Access': 'Доступ',
  'Access sections': 'Разделы управления доступом',
  'Assignments': 'Назначения',
  'Assignments {count} for {role}': 'Назначения {count} для роли «{role}»',
  'Show all assignments': 'Показать все назначения',
  'This role is unavailable.': 'Эта роль недоступна.',
  'Quick links': 'Быстрые ссылки',
  'Administrators': 'Администраторы',
  'Local Flint accounts and their role assignments.': 'Локальные учётные записи Flint и назначенные им роли.',
  'No administrators.': 'Администраторов нет.',
  'RBAC member': 'Участник RBAC',
  'No RBAC membership': 'Нет членства в RBAC',

  'Help: {name}': 'Справка: {name}',
  'Use the account’s identity source, such as flint-admin for a local Flint account.':
    'Укажите источник учётной записи. Например, flint-admin для локального администратора Flint.',
  'Enter the existing account’s ID in that identity source, not its name. For example: 1.':
    'Введите ID существующей учётной записи в выбранном источнике, а не её имя. Например: 1.',
  'Entire panel applies everywhere. One application scope applies only to a type and ID your app recognises, for example team / 42.':
    '«Вся панель» действует везде. Одна область действует только для типа и ID, известных вашему приложению, например team / 42.',
  'This deletes the role and removes all its assignments.':
    'Роль будет удалена, а все её назначения отозваны.',
  'This removes panel access and all role assignments for this member. The account is not deleted.':
    'Участник потеряет доступ к панели и все назначенные роли. Учётная запись не удаляется.',
  'This removes only this role assignment in the selected scope. Other assignments and the account are unchanged.':
    'Отзывается только это назначение роли в выбранной области. Другие назначения и учётная запись не изменятся.',
  'Define what someone can do. Assign the role to a member under Assignments to grant access.':
    'Роль определяет, что можно делать. Чтобы выдать эти права, назначьте её участнику на вкладке «Назначения».',
  'Access changed. Reload the latest state before editing.': 'Права доступа изменились. Загрузите актуальное состояние перед правкой.',
  'Access saved.': 'Изменения доступа сохранены.',
  'Access saved. Reload to see the latest state.': 'Изменения доступа сохранены. Обновите список, чтобы увидеть результат.',
  'Add member': 'Добавить участника',
  'Assign role': 'Назначить роль',
  'Assigned roles': 'Назначения ролей',
  'A role with this ID already exists.': 'Роль с таким ID уже существует.',
  'At least one global access manager must remain.': 'Должен остаться хотя бы один участник с глобальным правом управления доступом.',
  'This page expired. Reload it before retrying.': 'Страница устарела. Обновите её перед повторной попыткой.',
  'Could not confirm the save. Reload access before retrying.': 'Не удалось подтвердить сохранение. Обновите список перед повторной попыткой.',
  'Could not refresh the access list.': 'Не удалось обновить список доступа.',
  'Create role': 'Создать роль',
  'Edit role': 'Изменить роль',
  'Entire panel': 'Вся панель',
  'Member': 'Участник',
  'Member namespace': 'Источник участника',
  'Member subject': 'ID участника',
  'Members': 'Участники',
  'No members.': 'Участников нет.',
  'No permissions.': 'Разрешений нет.',
  'No role assignments.': 'Назначений ролей нет.',
  'No roles.': 'Ролей нет.',
  'Permissions': 'Разрешения',
  'Preserved permissions': 'Сохраняемые разрешения',
  'Inactive permissions': 'Неактивные разрешения',
  'These permissions do not grant access while their features are disabled. Select only those you want to remove.':
    'Пока функции отключены, эти разрешения не дают доступа. Отметьте только те, которые хотите удалить из роли.',
  'Remove from role': 'Удалить из роли',
  'Remove membership': 'Отозвать членство',
  'Remove membership for {name}?': 'Отозвать членство «{name}»?',
  'Revoke role': 'Отозвать роль',
  'Revoke {role} from {name} in {scope}?': 'Отозвать роль «{role}» у «{name}» в области «{scope}»?',
  'Role ID': 'ID роли',
  'Role name': 'Название роли',
  'Roles': 'Роли',
  'Scope': 'Область',
  'Scope ID': 'ID области',
  'Scope kind': 'Тип области',
  'Enter a value other than spaces.': 'Значение не может состоять только из пробелов.',
  'Choose a scope': 'Выберите область',
  'One application scope': 'Одна область приложения',
  'Use a kind and ID defined by your application. Suggestions come from existing assignments.':
    'Укажите тип и ID области из вашего приложения. Подсказки взяты из существующих назначений.',
  'Define what someone can do. Assign the role to a member below to grant access.':
    'Роль определяет, что можно делать. Чтобы выдать эти права, назначьте роль участнику ниже.',
  'Add an existing account using its identity source and user ID.': 'Добавьте существующий аккаунт по источнику и ID пользователя.',
  'Choose who gets the role and where it applies.': 'Выберите, кому выдать роль и где она будет действовать.',
  'Permissions: {count}': 'Разрешений: {count}',
  'Other permissions': 'Другие разрешения',
  'Resource: {name}': 'Ресурс: {name}',
  'View list': 'Просматривать список',
  'Manage': 'Управлять',
  'Find a permission': 'Поиск разрешения',
  '{selected} of {total} selected': 'Выбрано: {selected} из {total}',
  'No matching permissions. Your selection is unchanged.': 'Разрешения не найдены. Выбранные права не изменились.',
  'Clear the search to select an entire group.': 'Чтобы выбрать всю группу, очистите поиск.',
  'The access provider is read-only.': 'Источник прав доступен только для чтения.',
  'Access denied.': 'Доступ запрещён.',
  'Actions': 'Действия',
  'Active filters': 'Применённые фильтры',
  'Remove filter {name}': 'Снять фильтр {name}',
  'Empty string': 'Пустая строка',
  'Accent color': 'Цвет акцента',
  'Lower intensity softens the background without changing your chosen colors.':
    'Чем ниже интенсивность, тем мягче фон. Выбранные цвета сохраняются.',
  'Links use the first button color or the theme accent unless you select a link color. Flint adjusts the tone for contrast.':
    'Ссылки используют первый цвет кнопки или акцент темы, если не задан свой цвет. Flint подбирает тон для контраста.',
  'Administration': 'Администрирование',
  'Any': 'Любое',
  'Appearance': 'Оформление',
  'Appearance settings': 'Настройки оформления',
  'Apply': 'Применить',
  'Apply draft to current revision': 'Применить черновик к текущей версии',
  'Apply my changes': 'Применить мои изменения',
  'Back to application': 'Вернуться в приложение',
  'Background color': 'Цвет фона',
  'Background intensity': 'Интенсивность фона',
  'Background end color': 'Конечный цвет фона',
  'Background start color': 'Начальный цвет фона',
  'Account': 'Учётная запись',
  'Owner': 'Владелец',
  'Contact information': 'Контактная информация',
  'Account information': 'Информация об аккаунте',
  'Display name': 'Отображаемое имя',
  'Edit profile': 'Редактировать профиль',
  'Project brand': 'Бренд панели',
  'Brand name': 'Название панели',
  'Light theme logo': 'Логотип для светлой темы',
  'Dark theme logo': 'Логотип для тёмной темы',
  'Remove logo': 'Удалить логотип',
  'Save brand': 'Сохранить оформление',
  'Save name': 'Сохранить имя',
  'Save profile': 'Сохранить профиль',
  'PNG or WebP, up to 1 MiB and 1024 × 1024 pixels.': 'PNG или WebP, до 1 МиБ и 1024 × 1024 пикселей.',
  'Back to profile': 'К профилю',
  'Breadcrumbs': 'Хлебные крошки',
  'Cancel': 'Отмена',
  'Close notification': 'Закрыть уведомление',
  'Categories': 'Категории',
  'Create': 'Создать',
  'Discard changes': 'Отбросить изменения',
  'Discard unsaved changes?': 'Отбросить несохранённые изменения?',
  'Error': 'Ошибка',
  'Error code': 'Код ошибки',
  'Information': 'Информация',
  'Leave page': 'Покинуть страницу',
  'Notifications': 'Уведомления',
  'Unread notifications · {count}': 'Непрочитанные уведомления · {count}',
  'All notifications': 'Все уведомления',
  'All': 'Все',
  'Unread': 'Непрочитанные',
  'Mark all as read': 'Отметить все прочитанными',
  'No notifications yet.': 'Пока нет уведомлений.',
  'No unread notifications.': 'Нет непрочитанных уведомлений.',
  'Loading notifications…': 'Загружаем уведомления…',
  'Could not load notifications.': 'Не удалось загрузить уведомления.',
  'Could not mark notifications as read.': 'Не удалось отметить уведомления прочитанными.',
  'Your notification inbox changed. Reload the page.': 'Получатель уведомлений изменился. Обновите страницу.',
  'Choose a channel for each notification. Only verified contacts are available.': 'Выберите канал для каждого уведомления. Доступны только подтверждённые контакты.',
  'Required notification.': 'Обязательное уведомление.',
  'Channel for': 'Канал для',
  'Preference saved.': 'Настройка сохранена.',
  'Test Telegram': 'Проверка Telegram',
  'Send a test only to your verified contact. Regular notifications and sign-in codes are not affected.': 'На ваш подтверждённый контакт уйдёт только тестовое сообщение. Обычные уведомления и коды входа не изменятся.',
  'Send Telegram test': 'Отправить тест в Telegram',
  'The channel accepted the test. Check your Telegram.': 'Канал принял тестовое сообщение. Проверьте свой Telegram.',
  'This option is no longer available. Reload the page and choose again.': 'Этот вариант больше недоступен. Обновите страницу и выберите другой.',
  'A test was already requested. Try again in a minute.': 'Тест уже запрошен. Попробуйте ещё раз через минуту.',
  'Remove': 'Удалить',
  'Next page': 'Следующая страница',
  'Operation': 'Операция',
  'Reload current settings': 'Загрузить текущие настройки',
  'Request ID': 'Идентификатор запроса',
  'Success': 'Успешно',
  'SQL Inspector': 'SQL Inspector',
  'SQL Inspector overview': 'SQL Inspector, сводка',
  'SQL Inspector details': 'SQL Inspector, подробности',
  'Model fields': 'Поля моделей',
  'Field map': 'Карта полей',
  'Go field': 'Поле Go',
  'Storage': 'Хранение',
  'Schema': 'Схема',
  'Resource field': 'Поле ресурса',
  'Model relation': 'Связь модели',
  'Column found': 'Столбец найден',
  'Column missing': 'Нет столбца',
  'Cannot verify': 'Нельзя проверить',
  'Virtual field': 'Виртуальное поле',
  'No column': 'Без столбца',
  'Primary key': 'Первичный ключ',
  'Parent key': 'Ключ родителя',
  'Row position': 'Позиция строки',
  'Revision field': 'Поле версии',
  'Deletion timestamp': 'Время удаления',
  'Calculated value': 'Вычисляемое значение',
  'Stored calculation': 'Сохраняемый результат',
  'Relationship': 'Связь',
  'Checked columns: {count}': 'Проверено столбцов: {count}',
  'Missing columns: {count}': 'Нет столбцов: {count}',
  'Unverified: {count}': 'Не проверено: {count}',
  'Reload to check access and refresh this field map.': 'Обновите страницу, чтобы проверить доступ и заново загрузить карту полей.',
  'Page preparation': 'Подготовка страницы',
  '{duration} ms': '{duration} мс',
  'Query {number}': 'Запрос {number}',
  'Queries {count}': 'Запросов {count}',
  'With COUNT': 'С COUNT',
  'Without COUNT': 'Без COUNT',
  'Slow query': 'Медленный запрос',
  'Technical details': 'Технические детали',
  'Warning': 'Внимание',
  'Check the submitted fields.': 'Проверьте введённые данные.',
  'Check the highlighted field.': 'Проверьте выделенное поле.',
  'Check the highlighted fields ({count}).': 'Проверьте выделенные поля ({count}).',
  'Delete “{name}”?': 'Удалить «{name}»?',
  'Previous value': 'Предыдущее значение',
  'Record deleted. Could not refresh the list.': 'Запись удалена. Не удалось обновить список.',
  'Record updated. Could not refresh the list.': 'Запись изменена. Не удалось обновить список.',
  'Selected records updated. Could not refresh the list.': 'Выбранные записи изменены. Не удалось обновить список.',
  'Check colors in {mode} mode.': 'Проверьте цвета в режиме «{mode}».',
  'Choose a supported button fill.': 'Выберите поддерживаемую заливку кнопок.',
  'Choose a supported background fill.': 'Выберите поддерживаемую заливку фона.',
  'Choose an intensity from 0 to 100.': 'Выберите интенсивность от 0 до 100.',
  'Choose a supported palette.': 'Выберите поддерживаемую палитру.',
  'Choose system, light, or dark.': 'Выберите системный, светлый или тёмный режим.',
  'Clear filters': 'Сбросить фильтры',
  'Clear search': 'Очистить поиск',
  'Choose an option': 'Выберите вариант',
  'Insert image': 'Вставить изображение',
  'Insert video': 'Вставить видео',
  'Video unavailable.': 'Видео недоступно.',
  'Move video up': 'Переместить видео вверх',
  'Move video down': 'Переместить видео вниз',
  'Remove video from text': 'Убрать видео из текста',
  'No files to insert yet.': 'Пока нет файлов для вставки.',
  'Choose an image': 'Выбрать изображение',
  'Choose a video': 'Выбрать видео',
  'The file is attached now. Save the post to keep it in the text.': 'Файл прикрепится к записи сразу. Чтобы оставить его в тексте, сохраните запись.',
  'Uploading attachment…': 'Загрузка вложения…',
  'File attached. Reload the post to insert it.': 'Файл прикреплён. Обновите запись, чтобы вставить его.',
  'The attachment could not be uploaded.': 'Не удалось загрузить вложение.',
  'The upload result is unknown. Check attachments before retrying.': 'Результат загрузки неизвестен. Проверьте вложения перед повтором.',
  'Image unavailable.': 'Изображение недоступно.',
  'Move image up': 'Переместить изображение вверх',
  'Move image down': 'Переместить изображение вниз',
  'Remove file': 'Убрать файл',
  'Choose file': 'Выбрать файл',
  'Replace file': 'Заменить файл',
  'No file selected': 'Файл не выбран',
  'Prepared file': 'Подготовленный файл',
  'Available until': 'Доступен до',
  'Use this file': 'Выбрать этот файл',
  'Choose an MP4 file to create a compressed copy.': 'Для сжатой копии выберите файл MP4.',
  'Compression status unavailable.': 'Статус сжатия недоступен.',
  'Saved file': 'Сохранённый файл',
  'Upload failed': 'Не удалось загрузить файл',
  'Uploading file': 'Загрузка файла',
  'Finalizing file': 'Завершаем загрузку',
  'Connecting to WebSocket…': 'Подключаемся к WebSocket…',
  'WebSocket connected': 'WebSocket подключён',
  'Checking status over HTTP': 'Проверяем статус по HTTP',
  'Uploaded, not yet attached': 'Файл загружен, но ещё не прикреплён',
  'Save this record to attach the file.': 'Сохраните запись, чтобы прикрепить файл.',
  'Retry upload': 'Повторить загрузку',
  'Cancel upload': 'Отменить загрузку',
  'Do not attach': 'Не прикреплять',
  'Clear selection': 'Сбросить выбор',
  'Preparing compressed copy': 'Сжатие видео',
  'Compressed copy ready': 'Сжатая копия готова',
  'Compression failed; original kept': 'Не удалось сжать. Оригинал сохранён.',
  'Processing file': 'Обрабатываем файл',
  'Processed file ready': 'Обработанный файл готов',
  'Processing failed; original kept': 'Не удалось обработать файл. Оригинал сохранён.',
  'Retry processing': 'Повторить обработку',
  'Download processed file': 'Скачать обработанный файл',
  'Download': 'Скачать',
  'Download compressed copy': 'Скачать сжатую копию',
  'To resume an interrupted upload, select the same file again.': 'Чтобы продолжить прерванную загрузку, выберите тот же файл.',
  'Upload finished. Select the attachment to insert it.': 'Загрузка завершена. Выберите вложение для вставки.',
  'Attachments unavailable.': 'Вложения недоступны.',
  'Confirm attachment': 'Подтвердить вложение',
  'Retry compressed copy': 'Повторить сжатие',
  'Insert compressed copy': 'Вставить сжатую копию',
  'Preparing compressed copy…': 'Сжатая копия готовится…',
  'Compressed copy failed.': 'Не удалось подготовить сжатую копию.',
  'Create a compressed copy': 'Сделать сжатую копию',
  'Upload MP4 through the text editor.': 'Загрузите MP4 через текстовый редактор.',
  'New MP4 uploads automatically get a compressed copy.': 'Для новых MP4 автоматически создаётся сжатая копия.',
  'New files are processed automatically.': 'Новые файлы обрабатываются автоматически.',
  'The file can be saved before processing finishes.': 'Файл можно сохранить до конца обработки.',
  'Your original is kept and can be saved before processing finishes.': 'Оригинал сохранится. Запись можно сохранить до конца обработки.',
  'Up to': 'До',
  'Undo removal': 'Отменить удаление',
  'File will be removed when you save.': 'Файл будет убран после сохранения.',
  'Remove image from text': 'Убрать изображение из текста',
  'An image is not available for this record.': 'Изображение недоступно для этой записи.',
  'Text formatting': 'Форматирование текста',
  'HTML source': 'Исходный HTML',
  'Visual editor': 'Визуальный редактор',
  'Underline': 'Подчёркивание',
  'Clear formatting': 'Очистить форматирование',
  'Bullet list': 'Маркированный список',
  'Numbered list': 'Нумерованный список',
  'This markup cannot be edited visually without changes. Continue in HTML source.': 'При визуальном редактировании часть разметки изменится. Продолжите в исходном HTML.',
  'Bold': 'Жирный',
  'Italic': 'Курсив',
  'This formatted content cannot be opened.': 'Не удалось открыть форматированный текст.',
  'Search options': 'Поиск вариантов',
  'Remove {name}': 'Убрать {name}',
  'Select at least {count}.': 'Выберите не менее {count}.',
  'Selection limit reached ({count}).': 'Выбрано максимальное количество ({count}).',
  'Could not load selected options.': 'Не удалось загрузить выбранные варианты.',
  'Searching options…': 'Ищем варианты…',
  'No matching options.': 'Ничего не найдено.',
  'Could not search options.': 'Не удалось найти варианты.',
  'No selection': 'Не выбрано',
  'Clear value': 'Очистить значение',
  'Colors for mode': 'Цвета для режима',
  'Close navigation': 'Закрыть меню',
  'Close': 'Закрыть',
  'Close search': 'Закрыть поиск',
  'Color mode': 'Цветовой режим',
  'Compare your changes with the current record.': 'Сравните ваши изменения с текущей записью.',
  'Could not confirm the save. Check the current project appearance before retrying.': 'Сохранение не подтверждено. Проверьте оформление проекта перед повторной попыткой.',
  'Could not save project appearance.': 'Не удалось сохранить оформление проекта.',
  'Could not save the language.': 'Не удалось сохранить язык.',
  'Could not save your color mode.': 'Не удалось сохранить цветовой режим.',
  'Could not refresh the list.': 'Не удалось обновить список.',
  'Current palette is {palette}.': 'Текущая палитра — {palette}.',
  'Current value': 'Текущее значение',
  'Dashboard': 'Главная',
  'Dark': 'Тёмный',
  'Delete': 'Удалить',
  'Delete current record': 'Удалить текущую запись',
  'Delete this record?': 'Удалить эту запись?',
  'Move to trash': 'В корзину',
  'Move “{name}” to trash?': 'Переместить «{name}» в корзину?',
  'Move this record to trash?': 'Переместить эту запись в корзину?',
  'Restore': 'Восстановить',
  'Row actions': 'Действия с записью',
  'Open file': 'Открыть файл',
  'Open image: {name}': 'Открыть изображение: {name}',
  'Attachments': 'Вложения',
  'Loading attachments…': 'Загружаем вложения…',
  'Could not load the record.': 'Не удалось загрузить запись.',
  'Could not load attachments.': 'Не удалось загрузить вложения.',
  'No media attachments.': 'Нет изображений или видео.',
  'Image preview': 'Просмотр изображения',
  'Prepare image': 'Подготовить изображение',
  'Aspect ratio': 'Соотношение сторон',
  Free: 'Свободное',
  'Drag the photo or the frame to move it. Drag the corners to resize it. You can also use the arrow keys.': 'Перетащите фото или рамку. Размер меняется за углы. С клавиатуры используйте стрелки.',
  'Move crop frame': 'Переместить рамку',
  'Resize top left': 'Изменить верхний левый угол',
  'Resize top right': 'Изменить верхний правый угол',
  'Resize bottom left': 'Изменить нижний левый угол',
  'Resize bottom right': 'Изменить нижний правый угол',
  'Insert original': 'Вставить оригинал',
  'Crop and insert': 'Обрезать и вставить',
  'Preview unavailable. You can upload the original.': 'Предпросмотр недоступен. Можно загрузить оригинал.',
  'Cropping is unavailable for the allowed image formats. You can upload the original.': 'Разрешённые форматы не поддерживают обрезку в браузере. Можно загрузить оригинал.',
  'This crop is too large for browser processing. Use a smaller frame or insert the original.': 'Эта область слишком велика для обрезки в браузере. Уменьшите рамку или вставьте оригинал.',
  'Could not crop image. Try again or choose the original.': 'Не удалось обрезать изображение. Повторите или выберите оригинал.',
  'Close image preview': 'Закрыть просмотр изображения',
  'Image could not be loaded.': 'Не удалось загрузить изображение.',
  'Fit to window': 'По размеру окна',
  'Actual size': 'Исходный размер',
  'Select record {id}': 'Выбрать запись {id}',
  'Select all on this page': 'Выбрать все на этой странице',
  'Move selected to trash ({count})': 'В корзину ({count})',
  'Move selected records to trash?': 'Переместить выбранные записи в корзину?',
  'Restore selected ({count})': 'Восстановить выбранные ({count})',
  'Selected records moved to trash. Could not refresh the list.': 'Выбранные записи в корзине. Не удалось обновить список.',
  'Records restored. Could not refresh the list.': 'Записи восстановлены. Не удалось обновить список.',
  'Record restored. Could not refresh the list.': 'Запись восстановлена. Не удалось обновить список.',
  'Record moved to trash. Could not refresh the list.': 'Запись в корзине. Не удалось обновить список.',
  'Edit': 'Изменить',
  'Create from record': 'Создать на основе',
  'Edit {name} in table': 'Изменить «{name}» в таблице',
  'The record changed. Reload the list.': 'Запись изменилась. Обновите список.',
  'Saved. Reload the list to see the changes.': 'Сохранено. Обновите список, чтобы увидеть изменения.',
  'Changes saved. Continue to return to the previous page.': 'Изменения сохранены. Нажмите «Продолжить», чтобы вернуться.',
  'Continue': 'Продолжить',
  'Edit record': 'Редактирование записи',
  'Email': 'Электронная почта',
  'Enabled': 'Включено',
  'End color': 'Конечный цвет',
  'Enter a color in #RRGGBB format.': 'Введите цвет в формате #RRGGBB.',
  'Example link': 'Пример ссылки',
  'Field': 'Поле',
  'Fix the highlighted colors before applying.': 'Перед применением исправьте выделенные цвета.',
  'Filter': 'Применить фильтры',
  'Apply filters': 'Применить фильтры',
  'Reset filters': 'Сбросить фильтры',
  'Filters': 'Фильтры',
  'From palette': 'Из палитры',
  'Gradient': 'Градиент',
  'Button gradient animation': 'Переливание градиента кнопок',
  'Animate gradient': 'Включить переливание',
  'Animation speed': 'Скорость анимации',
  'Smooth': 'Плавная',
  'Fast': 'Быстрая',
  'Static': 'Статичная',
  'Gradient presets': 'Градиентные схемы',
  'Choose a palette for both light and dark modes.': 'Выберите общую палитру для светлой и тёмной темы.',
  'Compare the light and dark modes before applying changes.': 'Сравните светлую и тёмную темы перед сохранением.',
  'Invalid filters. Check the URL or reset the filters.': 'Некорректные фильтры. Проверьте адрес или сбросьте фильтры.',
  'Interface': 'Интерфейс',
  'Interface language': 'Язык интерфейса',
  'Language': 'Язык',
  'Leave without applying appearance changes?': 'Выйти без применения изменений оформления?',
  'Light': 'Светлый',
  'Link color': 'Цвет ссылок',
  'Mode colors': 'Цвета светлой и тёмной темы',
  'Name': 'Имя',
  'Navigation': 'Навигация',
  'New record': 'Новая запись',
  'Next': 'Далее',
  'Rows per page': 'Строк на странице',
  'Load more': 'Показать ещё',
  'First page': 'Первая страница',
  'No': 'Нет',
  'No matching pages.': 'Подходящих страниц нет.',
  'No records found.': 'Записи не найдены.',
  'No records available yet.': 'Пока нет доступных записей.',
  'No results for this search.': 'По вашему запросу ничего не найдено.',
  'Try changing or clearing your search.': 'Попробуйте изменить или очистить запрос.',
  'No records match these filters.': 'Нет записей с такими фильтрами.',
  'Try changing or resetting the filters.': 'Попробуйте изменить или сбросить фильтры.',
  'No records match this search and these filters.': 'По запросу с этими фильтрами ничего не найдено.',
  'Try changing your search or filters.': 'Попробуйте изменить запрос или фильтры.',
  'Trash is empty.': 'Корзина пуста.',
  'Reset filters to leave the trash.': 'Сбросьте фильтры, чтобы выйти из корзины.',
  'No records on this page.': 'На этой странице нет записей.',
  'Back to results': 'Вернуться к результатам',
  'No resources are available.': 'Нет доступных ресурсов.',
  'Office': 'Офис',
  'Office supplies': 'Канцелярские товары',
  'Pick end color': 'Выбрать конечный цвет',
  'Pick start color': 'Выбрать начальный цвет',
  'Open navigation': 'Открыть меню',
  'Pagination': 'Страницы',
  'Page background': 'Фон страницы',
  'Personal color mode': 'Личный цветовой режим',
  'Personal settings': 'Личные настройки',
  'Preview': 'Предпросмотр',
  'Preview category filters': 'Пример фильтров категорий',
  'Pick accent color': 'Выбрать цвет акцента',
  'Pick background color': 'Выбрать цвет фона',
  'Pick background end color': 'Выбрать конечный цвет фона',
  'Pick background start color': 'Выбрать начальный цвет фона',
  'Pick link color': 'Выбрать цвет ссылок',
  'Preview color mode': 'Тема предпросмотра',
  'Previous': 'Назад',
  'Primary button fill': 'Заливка основных кнопок',
  'Profile': 'Профиль',
  'Project appearance': 'Оформление проекта',
  'Project appearance changed': 'Оформление проекта изменилось',
  'Project appearance saved.': 'Оформление проекта сохранено.',
  'Project palette': 'Палитра проекта',
  'Project settings': 'Настройки проекта',
  'Record changed': 'Запись изменилась',
  'Save {title}': 'Сохранить «{title}»',
  'Saving section…': 'Сохраняем раздел…',
  'Section saved.': 'Раздел сохранён.',
  'Section changed': 'Раздел изменился',
  'Use current values': 'Принять актуальные значения',
  'Keep my changes': 'Оставить мои изменения',
  'Your changes are still a draft. Save again to apply them.': 'Ваши изменения остались в черновике. Сохраните раздел ещё раз, чтобы применить их.',
  'Other fields changed. Reopen the record before saving the whole form.': 'Другие поля изменились. Откройте запись заново, чтобы сохранить форму целиком.',
  'Section saved. You can no longer edit this record.': 'Раздел сохранён. Редактирование записи больше недоступно.',
  'Refresh': 'Обновить',
  'Resources': 'Ресурсы',
  'Reset appearance': 'Сбросить оформление',
  'Reset accent and link': 'Сбросить акцент и цвет ссылок',
  'Reset background': 'Сбросить фон',
  'Reset the background for this mode?': 'Сбросить фон для этой темы?',
  'Reset the accent and link color for this mode?': 'Сбросить акцент и цвет ссылок для этой темы?',
  'Return to dashboard': 'Вернуться на главную',
  'Review the current record before deleting it.': 'Просмотрите текущую запись перед удалением.',
  'Role': 'Роль',
  'Save': 'Сохранить',
  'Search': 'Поиск',
  'Search administration': 'Поиск по админке',
  'Search by name': 'Поиск по названию',
  'Search pages': 'Поиск страниц',
  'Security': 'Безопасность',
  'Account security': 'Безопасность аккаунта',
  'Settings': 'Настройки',
  'Sign out': 'Выйти',
  'Solid color': 'Сплошной цвет',
  'Start color': 'Начальный цвет',
  'System': 'Системный',
  'The operation could not be completed.': 'Не удалось выполнить действие.',
  'The project appearance was updated. Your draft is still in the preview.': 'Оформление проекта обновилось. Ваш черновик всё ещё в предпросмотре.',
  'The requested page could not be shown.': 'Не удалось показать запрошенную страницу.',
  'We could not verify your SSO session.': 'Не удалось проверить вашу сессию SSO.',
  'Try again in a moment. If this continues, sign in again.': 'Повторите попытку через несколько секунд. Если ошибка останется, войдите снова.',
  'Sign in again': 'Войти снова',
  'The result could not be confirmed. Check the record before retrying.': 'Результат не подтверждён. Проверьте запись перед повторной попыткой.',
  'The record changed. Review it before deleting.': 'Запись изменилась. Проверьте её перед удалением.',
  'The record is no longer available.': 'Запись больше недоступна.',
  'Use current settings': 'Использовать текущие настройки',
  'Use palette color': 'Цвет из палитры',
  'Use palette fill': 'Использовать заливку палитры',
  'View': 'Просмотреть',
  'View record': 'Просмотр записи',
  'Yes': 'Да',
  'Your change': 'Ваше изменение',
  'Your session expired. Sign in again before retrying.': 'Сессия истекла. Войдите снова перед повторной попыткой.',
  '{mode}. Switch to {next} mode': '{mode}. Переключить на режим «{next}»',
  'development build': 'версия разработки',
  'uncommitted changes': 'несохранённые в Git изменения',
  'Recent records': 'Недавние записи',
  'Role preview': 'Предпросмотр роли',
  'Read only. Your account and roles do not change.': 'Только чтение. Ваша учётная запись и её роли не меняются.',
  'Choose a role': 'Выберите роль',
  'Open preview': 'Открыть предпросмотр',
  'Loading…': 'Загрузка…',
  'Role preview is unavailable.': 'Предпросмотр роли недоступен.',
  'No matching roles.': 'Нет подходящих ролей.',
  'Search roles': 'Поиск ролей',
  'Heading': 'Заголовок',
  'Normal text': 'Обычный текст',
  'Block quote': 'Цитата',
  'Words: {words} · Characters: {characters}': 'Слов: {words} · Символов: {characters}',
  'Undo': 'Отменить',
  'Redo': 'Повторить',
  'Code block': 'Блок кода',
  'Insert table': 'Вставить таблицу',
  'Edit table': 'Изменить таблицу',
  'Rows': 'Строки',
  'Insert': 'Вставить',
  'This table does not fit in the document. Use fewer rows or columns.': 'Таблица не помещается в документ. Уменьшите число строк или столбцов.',
  'Add row': 'Добавить строку',
  'Add column': 'Добавить столбец',
  'Delete row': 'Удалить строку',
  'Delete column': 'Удалить столбец',
  'Delete table': 'Удалить таблицу',
  'No images yet. If this record has Attachments, add an image there and return to the editor.': 'Изображений пока нет. Если у записи есть «Вложения», добавьте туда изображение и вернитесь к редактору.',
  'Choose a supported language.': 'Выберите поддерживаемый язык.',
  'Batch edit': 'Пакетное редактирование',
  'Close batch edit': 'Закрыть пакетное редактирование',
  'Apply to selected ({count})': 'Применить к выбранным ({count})',
  'Apply to all editable ({count})': 'Применить ко всем ({count})',
  'Fill column': 'Заполнить столбец',
  'Column': 'Столбец',
  'Value': 'Значение',
  'Review changes': 'Проверить изменения',
  'Checking changes…': 'Проверяем изменения…',
  'Save changes': 'Сохранить изменения',
  'Saving changes…': 'Сохраняем изменения…',
  'Back to editing': 'Вернуться к правке',
  'Preview changes': 'Предпросмотр изменений',
  'No changes to save.': 'Нет изменений для сохранения.',
  'Unchanged rows skipped: {count}.': 'Пропущено неизменённых строк: {count}.',
  'Edited rows: {count}': 'Изменено строк: {count}',
  'Some edited rows are no longer available. Your draft has been kept.': 'Некоторые изменённые строки больше недоступны. Черновик остался на этой странице.',
  'Edited cells: {count}': 'Изменено ячеек: {count}',
  'Was': 'Было',
  'Will be': 'Будет',
  'Original': 'Исходное',
  'Current': 'Актуальное',
  'Keep my value': 'Оставить моё',
  'Use current value': 'Взять актуальное',
  'Clear': 'Очистить',
  'Resolve conflicts before reviewing changes again.': 'Разрешите конфликты и повторите проверку изменений вручную.',
  'One or more records changed since they were opened.': 'Одна или несколько записей изменились с момента открытия.',
  'Review the changes again before saving.': 'Проверьте изменения заново перед сохранением.',
  'The save result could not be confirmed. Reload current rows before retrying.': 'Результат сохранения не подтверждён. Обновите строки перед повторной попыткой.',
  'Reload current rows': 'Обновить текущие строки',
  'Read-only': 'Только чтение',
  'Updated records: {count}.': 'Обновлено записей: {count}.',
  'Check the submitted batch edit records and fields.': 'Проверьте переданные записи и поля пакетного редактирования.',
  'Search staff': 'Поиск сотрудников',
  'Employees: {count}': 'Сотрудников: {count}',
  'Employee': 'Сотрудник',
  'Employee profile': 'Профиль сотрудника',
  'No staff members found.': 'Сотрудники не найдены.',
  'Staff profile updated.': 'Профиль сотрудника обновлён.',
  'This staff profile changed since you opened it.': 'Профиль сотрудника изменился с момента открытия.',
  'Review the latest values before saving again.': 'Проверьте актуальные значения перед повторным сохранением.',
  'Reload current profile': 'Загрузить актуальный профиль',
  'The employee profile is no longer accessible.': 'Профиль сотрудника больше недоступен.',
  'Could not load the employee profile.': 'Не удалось загрузить профиль сотрудника.',
  'Browse tree': 'Открыть дерево',
  'Close tree': 'Скрыть дерево',
  'Search tree': 'Поиск по дереву',
  'Search {label}': 'Поиск: {label}',
  'Expand {name}': 'Развернуть: {name}',
  'Collapse {name}': 'Свернуть: {name}',
  'No matching items.': 'Подходящих элементов не найдено.',
  'More items exist. Narrow your search to see others.': 'Показаны не все элементы. Уточните поиск.',
  'Could not load tree options.': 'Не удалось загрузить узлы дерева.',
  'Could not load child items.': 'Не удалось загрузить дочерние элементы.',
  'Could not search tree options.': 'Не удалось выполнить поиск по дереву.',
  'Branch': 'Ветка',
  'Items: {count}': 'Элементов: {count}',
  'Save gallery': 'Сохранить галерею',
  'Gallery saved.': 'Галерея сохранена.',
  'This gallery changed since you opened it.': 'Галерея изменилась с момента открытия.',
  'Reload the latest gallery before saving again.': 'Загрузите актуальную галерею перед повторным сохранением.',
  'Reload gallery': 'Обновить галерею',
  'Drop files here or choose files to upload.': 'Перетащите файлы сюда или выберите их с диска.',
  'Add files': 'Добавить файлы',
  'No gallery items yet.': 'В галерее пока нет файлов.',
  'Cover': 'Обложка',
  'Set as cover': 'Сделать обложкой',
  'Uploading...': 'Загрузка...',
  'Uploaded, unsaved': 'Загружено, не сохранено',
  'Marked for removal': 'Помечено к удалению',
  'Undo remove': 'Вернуть',
  'Move {name} earlier': 'Переместить раньше: {name}',
  'Move {name} later': 'Переместить позже: {name}',
  'Save this record first to manage gallery items.': 'Сначала сохраните запись, чтобы управлять галереей.',
  'File exceeds maximum allowed size.': 'Файл превышает максимально допустимый размер.',
  'Unsupported file type.': 'Неподдерживаемый тип файла.',
  'Select an option': 'Выберите значение',
  'Choose a valid option.': 'Выберите допустимое значение.',
  'Enter a valid date (YYYY-MM-DD).': 'Укажите корректную дату (ГГГГ-ММ-ДД).',
  'This profile changed since you opened it.': 'Профиль изменился с момента открытия.',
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

function lookupCatalog(key: string, message: string) {
  const builtIn = (key === 'ru' || key.startsWith('ru-')) && Object.hasOwn(russian, message)
  return lookupHostMessage(key, message) ?? (builtIn ? russian[message] : undefined)
}

const errors: Record<string, [string, string]> = {
  workspace_save_failed: ['Could not save settings.', russian['Could not save settings.']!],
  workspace_changed: ['These settings changed elsewhere. Reload to review them.', russian['These settings changed elsewhere. Reload to review them.']!],
  workspace_too_large: ['These settings exceed the size limit.', 'Настройки превышают допустимый размер.'],
  invalid_workspace: ['Invalid workspace settings.', 'Некорректные персональные настройки.'],
  invalid_filters: ['Invalid filters. Check the URL or reset the filters.', russian['Invalid filters. Check the URL or reset the filters.']!],
  invalid_request: ['Invalid panel request.', 'Некорректный запрос к панели.'],
  invalid_import: ['Invalid import file or column mapping.', 'Проверьте формат файла и сопоставление столбцов.'],
  import_stale: ['The import preview is out of date. Preview the file again.', 'Предпросмотр устарел. Проверьте файл ещё раз.'],
  import_limit: ['The import exceeds the configured limits.', russian['The import exceeds the configured limits.']!],
  import_max_length: ['Use at most {limit} characters.', 'Максимальное число символов — {limit}.'],
  invalid_value: ['Provide a valid value.', 'Некорректное значение.'],
  unavailable_relation: ['No available record matches this value.', 'Среди доступных записей нет такого значения.'],
  duplicate_key: ['The file repeats this match key.', 'Ключ повторяется в файле.'],
  duplicate_value: ['The file repeats this unique value.', 'Значение повторяется в файле.'],
  ambiguous_match: ['More than one record matches this key.', 'Найдено несколько подходящих записей.'],
  trashed_match: ['A matching record is in the trash.', 'Подходящая запись в корзине.'],
  unique_conflict: ['This value is already in use.', 'Значение уже используется.'],
  operation_denied: ['This operation is unavailable.', 'Операция недоступна.'],
  request_too_large: ['The panel request is too large.', 'Запрос к панели слишком большой.'],
  delete_values: ['A delete request cannot contain field values.', 'Запрос на удаление не может содержать значения полей.'],
  check_fields: ['Check the submitted fields.', russian['Check the submitted fields.']!],
  record_changed: ['This record changed since you opened it.', 'Эта запись изменилась после открытия.'],
  field_required: ['This field is required.', russian['This field is required.']!],
  field_value_required: ['Enter a value for this field.', 'Введите значение.'],
  invalid_text: ['Enter a valid text value.', 'Введите корректный текст.'],
  invalid_html: ['Enter HTML as text.', 'Введите HTML в виде текста.'],
  invalid_richtext: ['Enter valid formatted text (up to 32 KB).', 'Введите корректный форматированный текст (до 32 КБ).'],
  invalid_textarea: ['Enter a valid text value.', 'Введите корректный текст.'],
  invalid_boolean: ['Choose a valid boolean value.', 'Выберите «Да» или «Нет».'],
  price_changed: ['The price changed. Review the new amount and save again.', 'Цена изменилась. Проверьте новую сумму и сохраните ещё раз.'],
  invalid_slug: ['Use lowercase letters, numbers and single hyphens.', 'Используйте строчные буквы, цифры и одиночные дефисы.'],
  invalid_choice: ['Select an available option.', 'Выберите доступный вариант.'],
  invalid_integer: ['Enter a valid integer.', 'Введите целое число.'],
  field_readonly: ['This field cannot be changed.', 'Это поле нельзя изменить.'],
  unknown_field: ['This field is unknown.', 'Неизвестное поле.'],
  invalid_revision: ['The revision is invalid.', 'Некорректная версия.'],
  invalid_snapshot: ['Reopen the record before saving.', russian['Reopen the record before saving.']!],
  invalid_section_values: ['Provide the values for this section.', 'Передайте значения полей секции.'],
  invalid_palette: ['Choose a supported palette.', russian['Choose a supported palette.']!],
  invalid_fill: ['Choose a supported button fill.', russian['Choose a supported button fill.']!],
  invalid_background_fill: ['Choose a supported background fill.', russian['Choose a supported background fill.']!],
  invalid_background_intensity: ['Choose an intensity from 0 to 100.', russian['Choose an intensity from 0 to 100.']!],
  invalid_color: ['Enter a color in #RRGGBB format.', russian['Enter a color in #RRGGBB format.']!],
  invalid_mode: ['Choose system, light, or dark.', russian['Choose system, light, or dark.']!],
  appearance_changed: ['The project appearance changed since you opened it.', 'Оформление проекта изменилось после открытия.'],
  appearance_forbidden: ['You cannot change the project appearance.', 'У вас нет права менять оформление проекта.'],
  appearance_signin: ['Sign in to save your appearance.', 'Войдите, чтобы сохранить оформление.'],
  session_expired: ['Your session expired. Sign in again before retrying.', russian['Your session expired. Sign in again before retrying.']!],
  operation_failed: ['The operation could not be completed.', russian['The operation could not be completed.']!],
  unconfirmed_mutation: ['The result could not be confirmed. Check the record before retrying.',
    russian['The result could not be confirmed. Check the record before retrying.']!],
  unauthenticated: ['Sign in to continue.', 'Войдите, чтобы продолжить.'],
  sso_unavailable: ['SSO verification is temporarily unavailable. Your changes were not saved. Try again.',
    'Проверка SSO временно недоступна. Изменения не сохранены. Повторите попытку.'],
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
  const message = code && Object.hasOwn(errors, code) ? errors[code] : undefined
  if (!message) return fallback
  const key = localeKey(language)
  const custom = lookupCatalog(key, `error.${code}`) ?? (key !== 'en' && !key.startsWith('en-') ? lookupCatalog(key, message[0]) : undefined)
  if (custom !== undefined) return interpolate(custom, parameters)
  if (key === 'ru' || key.startsWith('ru-')) return interpolate(message[1], parameters)
  return interpolate(fallback || message[0], parameters)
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

interface LocaleState {
  language: Language
  revision: string
  saving: boolean
  error: string
  locales: readonly LocaleSpec[]
}

let state: LocaleState = { language: 'en', revision: '0', saving: false, error: '', locales: defaultLocales }
let feedbackMessages: ShellProps['feedbackMessages']
let localeRouter: Pick<Router, 'reload'> | undefined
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
  initialize(router: Pick<Router, 'reload'>, props: ShellProps) {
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
      const { response, data } = await requestJSON<Pick<ShellProps, 'locale' | 'localeRevision'> & { syncWarning?: unknown }>(
        url, 'POST', { locale }, { 'X-Flint-Feedback-Catalog': 'inertia' },
      )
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
