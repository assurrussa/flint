import { panelURL } from './panelPath.ts'
import type { Router } from '@inertiajs/core'

import type { FailureDetails, Localized, ShellProps } from './contracts.ts'
import { notifyServer, readNotification } from './feedback.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export type Language = 'en' | 'ru'
export type Parameters = Record<string, string | number>

const russian: Record<string, string> = {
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
  'Arrange widgets': 'Настроить виджеты',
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
  'Active filters: {count}': 'Применено фильтров: {count}',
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
  'Record restored. Could not refresh the list.': 'Запись восстановлена. Не удалось обновить список.',
  'Record moved to trash. Could not refresh the list.': 'Запись в корзине. Не удалось обновить список.',
  'Edit': 'Изменить',
  'Create from record': 'Создать на основе',
  'Edit {name} in table': 'Изменить «{name}» в таблице',
  'The record changed. Reload the list.': 'Запись изменилась. Обновите список.',
  'Saved. Reload the list to see the changes.': 'Сохранено. Обновите список, чтобы увидеть изменения.',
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
}

const errors: Record<string, [string, string]> = {
  invalid_filters: ['Invalid filters. Check the URL or reset the filters.', russian['Invalid filters. Check the URL or reset the filters.']!],
  invalid_request: ['Invalid panel request.', 'Некорректный запрос к панели.'],
  request_too_large: ['The panel request is too large.', 'Запрос к панели слишком большой.'],
  delete_values: ['A delete request cannot contain field values.', 'Запрос на удаление не может содержать значения полей.'],
  check_fields: ['Check the submitted fields.', russian['Check the submitted fields.']!],
  record_changed: ['This record changed since you opened it.', 'Эта запись изменилась после открытия.'],
  field_required: ['This field is required.', 'Это поле обязательно.'],
  field_value_required: ['Enter a value for this field.', 'Введите значение.'],
  invalid_text: ['Enter a valid text value.', 'Введите корректный текст.'],
  invalid_html: ['Enter HTML as text.', 'Введите HTML в виде текста.'],
  invalid_richtext: ['Enter valid formatted text (up to 32 KB).', 'Введите корректный форматированный текст (до 32 КБ).'],
  invalid_textarea: ['Enter a valid text value.', 'Введите корректный текст.'],
  invalid_boolean: ['Choose a valid boolean value.', 'Выберите «Да» или «Нет».'],
  price_changed: ['The price changed. Review the new amount and save again.', 'Цена изменилась. Проверьте новую сумму и сохраните ещё раз.'],
  invalid_choice: ['Select an available option.', 'Выберите доступный вариант.'],
  invalid_integer: ['Enter a valid integer.', 'Введите целое число.'],
  field_readonly: ['This field cannot be changed.', 'Это поле нельзя изменить.'],
  unknown_field: ['This field is unknown.', 'Неизвестное поле.'],
  invalid_revision: ['The revision is invalid.', 'Некорректная версия.'],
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
}

function interpolate(message: string, parameters?: Parameters) {
  return parameters ? message.replace(/\{(\w+)\}/g, (_, name) => String(parameters[name] ?? `{${name}}`)) : message
}

export function translate(language: Language, message: string, parameters?: Parameters) {
  return interpolate(language === 'ru' && Object.hasOwn(russian, message) ? russian[message]! : message, parameters)
}

export function localized(language: Language, fallback: string, choices?: Localized) {
  return choices?.[language] || fallback
}

export function localizedError(language: Language, fallback = '', code?: string, parameters?: Parameters) {
  const message = code && Object.hasOwn(errors, code) ? errors[code] : undefined
  if (!message) return fallback
  return interpolate(language === 'ru' ? message[1] : fallback || message[0], parameters)
}

export function recordCount(language: Language, count: number) {
  if (language === 'en') return `${count} ${count === 1 ? 'record' : 'records'}`
  const form = new Intl.PluralRules('ru').select(count)
  return `${count} ${form === 'one' ? 'запись' : form === 'few' ? 'записи' : 'записей'}`
}

interface LocaleState {
  language: Language
  revision: string
  saving: boolean
  error: string
}

let state: LocaleState = { language: 'en', revision: '0', saving: false, error: '' }
let feedbackMessages: ShellProps['feedbackMessages']
let localeRouter: Pick<Router, 'reload'> | undefined
const subscribers = new Set<() => void>()

function publish(patch: Partial<LocaleState>) {
  state = { ...state, ...patch }
  document.documentElement.lang = state.language
  for (const subscriber of subscribers) subscriber()
}

function localePreference(language: unknown, revision: unknown): Pick<LocaleState, 'language' | 'revision'> | undefined {
  if (language !== 'en' && language !== 'ru') return
  if (typeof revision !== 'string' || !/^\d+$/.test(revision)) return
  return { language, revision }
}

function hasCatalog(messages: unknown): messages is NonNullable<ShellProps['feedbackMessages']> {
  return Boolean(messages && typeof messages === 'object' && !Array.isArray(messages))
}

function receive(locale: unknown, localeRevision: unknown, messages: ShellProps['feedbackMessages']) {
  const preference = localePreference(locale, localeRevision)
  if (!preference) return
  const { language, revision } = preference
  if (BigInt(revision) < BigInt(state.revision)) return
  // A partial response can still contain the previous catalog after Inertia merges its props.
  if (language !== state.language && (!hasCatalog(messages) || messages === feedbackMessages)) return
  if (hasCatalog(messages)) feedbackMessages = messages
  if (language !== state.language || revision !== state.revision) publish({ language, revision, error: '' })
}

function reloadCatalog(isActive: () => boolean) {
  return new Promise<void>(resolve => {
    let started = false
    let fresh: ShellProps | undefined
    const only = ['locale', 'localeRevision', 'feedbackMessages']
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
          receive(fresh.locale, fresh.localeRevision, fresh.feedbackMessages)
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
    receive(props.locale ?? 'en', props.localeRevision ?? '0', props.feedbackMessages)
  },
  getState: () => state,
  subscribe(subscriber: () => void) {
    subscribers.add(subscriber)
    return () => { subscribers.delete(subscriber) }
  },
  receive(props: ShellProps) {
    receive(props.locale ?? 'en', props.localeRevision ?? '0', props.feedbackMessages)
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
