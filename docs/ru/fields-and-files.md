# Поля, фильтры, файлы и локализация

Пакет `github.com/assurrussa/flint/resource/fields` предоставляет декларативный
набор полей с единой серверной валидацией и готовыми контролами для React 19 и
Vue 3.5. Только поля с явной опцией `fields.Editable()` принимают значения на
запись.

## Расширенные структурированные поля

Помимо базовых `Text`, `Textarea`, `Integer` (с опцией `fields.Currency`), `Decimal`, `Boolean`,
`Date`, `DateTime`, `Select`, `MultiSelect`, `Slug` и `Rating`, Flint включает
готовые поля для сложных данных:

| Конструктор | Назначение и опции |
| --- | --- |
| `fields.KeyValue` | Редактор пар ключ–значение (`map[string]string`). Опции: `fields.MaxPairs`, `fields.KeyValueLabels`, `fields.KeyValuePlaceholders`. |
| `fields.Color` | Выбор цвета с нормализацией `#rrggbb` и серверной проверкой HEX-формата. |
| `fields.Markdown` | Лениво подгружаемый Markdown-редактор с переключением предпросмотра (0 КБ в холодном бандле списков и простых форм). |
| `fields.Code` | Лениво подгружаемый редактор кода (`fields.CodeLanguage`, `fields.CodeLineNumbers`, `fields.CodeRows`). |
| `fields.JSONRepeater` | Повторяемый массив объектов в одной JSON-колонке (`fields.MinItems`, `fields.MaxItems`, `fields.RepeaterReorderable`, `fields.RepeaterAddLabel`). |
| `fields.Tags` | Свободный ввод тегов в JSON-массив (`fields.TagSuggestions`, `fields.MaxTagLength`, `fields.MaxItems`). |

```go
productFields := []flint.Field{
    fields.Color("accent", "Акцентный цвет", fields.Editable()),
    fields.KeyValue("specs", "Характеристики", fields.Editable(), fields.MaxPairs(25)),
    fields.Markdown("description", "Описание", fields.Editable()),
    fields.Code("snippet", "HTML-вставка", fields.Editable(), fields.CodeLanguage("html")),
    fields.Tags("tags", "Теги", fields.Editable(), fields.TagSuggestions("новинка", "хит")),
}
```

## Условия `When` и мульти-фильтры `WhereIn`

Условия видимости полей и секций `resource.When` поддерживают операторы
сравнения и проверки списков: `Equal`, `NotEqual`, `In`, `NotIn`, `Empty` и
`NotEmpty`. Сервер проверяет те же условия при сохранении, чтобы скрытые поля
нельзя было подменить напрямую.

Для фильтрации списка сразу по нескольким значениям (SQL `WHERE col IN (...)`)
используйте `fields.FilterMultiSelect()` на поле или конструктор `crud.In`:

```go
filters := []crud.Filter[Order]{
    crud.In("status", "Статус", orderStatuses,
        func(q *model.Builder[Order], vals []string) *model.Builder[Order] {
            return q.WhereIn("status", vals)
        },
    ),
}
```

## Файлы, галереи и RichText

- **Обычные загрузки и превью:** `fields.File` и `fields.FileFromProfile`
  хранят загруженные файлы на выбранном диске Laravel Go, а общие лимиты
  размеров и MIME-типов выносятся в именованные профили `Config.UploadProfiles`.
  Для отображения уже готовых URL изображений используются `fields.Image` и
  `fields.Avatar`.
- **Медиа-галерея:** `fields.Gallery` отображает фото и видео-файлы с
  переупорядочиванием и предпросмотром.
- **Возобновляемые загрузки (TUS):** для крупных видео и файлов подключите
  опциональный модуль `github.com/assurrussa/flint/integrations/gouploads` (и
  при необходимости `integrations/mediaresizer`). Загрузка переиспользует уже
  объявленное поле и политику строки без отдельных списков разрешения.
- **Общий редактор `fields.RichText`:** сохраняет валидированные узлы документа
  (никогда не исполняемый HTML/скрипты) и привязывает загруженные вложения по
  авторизованным идентификаторам отдельно от тела текста.

## Локализация через `lang/*.json` (Laravel Go v0.5.0)

Флаги `fields.CreateOnly()` и `fields.UpdateOnly()` ограничивают видимость и
редактирование поля только операцией создания или обновления (проверка
выполняется на сервере fail-closed). Встраиваемые Go-структуры с тегом
`db:",embed"` мапятся по именам `<prefix>_<column>`.

На Laravel Go `v0.5.0` Flint интегрируется со стандартным пакетом
`go.laravel.com/lang`: переводы интерфейса из файлов `lang/ru.json`,
`lang/en.json` и других локалей вашего приложения подхватываются автоматически.
Переводы в `flint.Locale(flint.LocaleOptions{...})` позволяют задать список
доступных языков и точечно переопределить системные подписи, а для
мультиязычных значений колонок модели используйте `fields.Translatable()`
([Translated resource fields](../fields-and-files.md)).
