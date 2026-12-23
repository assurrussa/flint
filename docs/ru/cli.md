# Команды Artisan CLI

До подключения `flint.New` в `main.go` стартовый каркас и клиентский каталог
можно создать автономной командой:

```sh
go run github.com/assurrussa/flint/cmd/flint install --client=react --auth=host
go run github.com/assurrussa/flint/cmd/flint prepare-ui --client=react
```

После регистрации панели через `panel.Run(...)` или `laravel.Options.Packages`
все команды `flint:*` доступны через `go run . list` и `go run . <команда> --help`.
Недоступные в текущей конфигурации команды (например, управление аккаунтами при
отключённом `IndependentAuth`) сообщают о недостающей конфигурации и не
изменяют данные.

## Установка, диагностика и обновление

| Команда | Назначение |
| --- | --- |
| `flint:install` | Генерирует `internal/panel/panel.go` (`--client=react\|vue`, `--auth=host\|independent`, `--base-path`, `--ui`). |
| `flint:doctor` | Проверяет конфиг, миграции, схемы БД, манифест клиента, почту и адаптеры (`--strict`, `--json`, `--index-prefix`). |
| `flint:upgrade` | Проверяет актуальность SDK/контракта и мигрирует устаревшие `file:flint-sdk.tgz` на npm (`--apply`, `--json`). |
| `flint:prepare-ui` | Подготавливает или обновляет клиентский каталог `flint-ui/<client>` по текущим шаблонам. |

## Генераторы кода (`flint:make:*`)

| Команда | Назначение |
| --- | --- |
| `flint:make:module` | Создаёт каркас `flint.Module` (`--auth=host\|rbac\|panel`, `--kind=resources`). |
| `flint:make:resource` | Генерирует `flint.Model` по существующей Go-модели (`--suggest`, `--fields`, `--revision-column`). |
| `flint:make:grid` | Создаёт автономный экран `GetGrid` + `RenderGrid` без CRUD (`--auth`, `--route`). |
| `flint:make:form` | Создаёт автономную форму `GetForm` + `RenderForm` + JSON POST-обработчик (`--auth`, `--route`). |
| `flint:make:action` | Создаёт типизированное действие записи `Action[T]` или `FormAction[T, In]` (`--form`, `--danger`). |
| `flint:make:relation-manager` | Создаёт менеджер связанной таблицы для `flint.Resource[T].RelationManagers` (`--relation`, `--target`, `--allow-create`, `--allow-edit`). |
| `flint:make:page` | Создаёт кастомную Inertia-страницу (Go + React/Vue компонент, `--auth`, `--client=react\|vue\|both`). |
| `flint:make:field` | Создаёт кастомное поле ресурса (Go + React/Vue компонент с автообнаружением в `fields/`). |
| `flint:make:cell` | Создаёт кастомный компонент ячейки (`cells/<kebab>.{tsx,vue}` + Go-хелпер с `DisplayComponent` или `--index-only`). |
| `flint:make:widget` | Создаёт кастомный виджет дашборда (Go + React/Vue компонент с автообнаружением в `widgets/`). |

## Управление администраторами, правами и адаптерами

| Команда | Назначение |
| --- | --- |
| `flint:admin:create EMAIL` | Интерактивно создаёт независимого администратора (первый аккаунт становится владельцем). |
| `flint:admin:list` | Показывает список независимых администраторов, статус, наличие MFA и дату удаления (`--trashed`, `--json`). |
| `flint:admin:password EMAIL` | Меняет пароль администратора и отзывает все его активные сессии. |
| `flint:admin:mfa:reset EMAIL` | Сбрасывает MFA-факторы и отзывает сессии администратора (`--force` без подтверждения). |
| `flint:admin:owner EMAIL` | Назначает существующего независимого администратора владельцем панели. |
| `flint:admin:access:bootstrap NAMESPACE SUBJECT` | Выдаёт права управления ролями первому сотруднику в режиме хост-логина. |
| `flint:invitations:recover` | Восстанавливает незавершённые приглашения администраторов (`--isolated` при распределённых блокировках). |
| `flint:mcp` | Запускает локальный stdio MCP-сервер записей по выданному токену доступа. |
| `flint:mcp-dev` | Запускает локальный Developer MCP для инспекции метаданных страниц и форм из IDE. |
| `flint:uploads:work` | Запускает внешний воркер обработки загрузок адаптера GoUploads. |

Полный перечень флагов и форматов JSON-вывода см. в [английском справочнике CLI](../cli.md).
