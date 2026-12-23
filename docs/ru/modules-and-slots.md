# Модули, жизненный цикл и слоты интерфейса

Вся панель в Flint собирается из независимых модулей `flint.Module`. Каждый
модуль явно объявляет свои маршруты, пункты меню, ресурсы, виджеты, слоты,
миграции и серверные сервисы. Отключение модуля убирает его маршруты и ссылки
из интерфейса, не удаляя сохранённые таблицы и данные.

## Состав `flint.Module`

| Поле модуля | Что добавляет |
| --- | --- |
| `ID` | Уникальный стабильный идентификатор модуля (например `"billing.reports"`). |
| `Requires` | Список ID других модулей, без которых запуск панели завершится ошибкой. |
| `Routes` | Панельные маршруты (`flint.Prefix`, `flint.Get`, `flint.GetGrid`, `flint.GetForm`, `flint.Post`). |
| `Navigation` | Группы и пункты бокового меню (если не заданы прямо на маршруте через `.Menu(...)`). |
| `Resources` | Вклад дополнительных `flint.Registration` в общий `flint.CRUD()`. |
| `ResourcePatches` | Расширение существующих ресурсов через `flint.ExtendResource[T]`. |
| `Widgets` | Виджеты дашборда (`dashboard.Metric`, `dashboard.Chart`, `dashboard.Actions`). |
| `Slots` / `Share` | Позиции для клиентских слотов и передача авторизованных данных через `flint.ShareSlot`. |
| `NavigationBadges` | Динамические счётчики и бейджи на пунктах сайдбара. |
| `Migrations` | Миграции таблиц, принадлежащих этому модулю. |

## Жизненный цикл и `panel.Run`

Модули, которым нужны фоновые процессы (обновление снимков RCU в `Access`,
почтовый воркер `IndependentAuth`, готовность SSO), запускаются автоматически
при старте сервера через `panel.Run(bootstrap.Options())`:

- Консольные команды (`migrate`, `flint:doctor`, генераторы) не запускают
  HTTP-воркеры и не требуют собранного фронтенда.
- Если приложение вызывает `app.Serve` самостоятельно, оберните вызов в
  `panel.RunServerRuntime(ctx, fn)` — при пропуске этого шага Flint запишет
  явную диагностическую ошибку при первом запросе и покажет её в `flint:doctor`.

## 13 позиций слотов интерфейса и `ShareSlot`

Слоты позволяют встроить собственный React/Vue-компонент в любую стандартную
точку оболочки без переписывания встроенных страниц:

| Константа Go | Позиция в интерфейсе |
| --- | --- |
| `flint.SlotHeader` | Верхняя панель заголовка |
| `flint.SlotSidebar` | Боковая навигация |
| `flint.SlotBreadcrumbs` | Область хлебных крошек |
| `flint.SlotFooter` | Нижний колонтитул оболочки |
| `flint.SlotDashboardBefore` | Над сеткой виджетов дашборда |
| `flint.SlotDashboardAfter` | Под сеткой виджетов дашборда |
| `flint.SlotResourceIndexBefore` | Над таблицей списка ресурса |
| `flint.SlotResourceIndexAfter` | Под таблицей списка ресурса |
| `flint.SlotResourceHeaderActions` | Кнопки рядом с заголовком ресурса |
| `flint.SlotResourceFormBefore` | Над полями формы ресурса |
| `flint.SlotResourceFormAfter` | Под полями формы ресурса |
| `flint.SlotResourceFormAside` | Боковая колонка формы ресурса |
| `flint.SlotResourceDetail` | Внутри карточки просмотра записи |

Объявите слот в модуле и передайте ему безопасные данные через `flint.ShareSlot`:

```go
func AnnouncementBanner() flint.Module {
    return flint.Module{
        ID: "app.announcement",
        Slots: []flint.Slot{
            {ID: "app.banner", Position: flint.SlotDashboardBefore, Order: 10},
        },
        Share: func(r *web.Request, state *flint.PanelState) error {
            flint.ShareSlot(state, "app.banner", inertia.Props{
                "text": "Плановое обслуживание в субботу с 03:00 UTC.",
            })
            return nil
        },
    }
}
```

Передавайте в `ShareSlot` только проверенные и безопасные для текущего зрителя
данные. На клиенте зарегистрируйте компонент под ключом `"app.banner"` в
`flintBuild(..., { slots: { 'app.banner': './slots/Banner.tsx' } })`.

Подробнее о разработке модулей и расширении ресурсов — в [английском гиде по модулям](../modules.md)
и [практических рецептах](recipes.md).
