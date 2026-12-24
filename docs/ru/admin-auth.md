# Независимый вход, MFA и SSO

Если у проекта нет собственного входа или нужно полностью изолировать учётные
записи и сессии администраторов от пользователей основного сайта, подключите
модуль `flint.IndependentAuth(cfg...)`.

## Базовое включение

Передайте в `IndependentAuthPanel` файловую систему клиента, например
`flintreact.FS()` из `github.com/assurrussa/flint-assets/react`.

<!-- source: testdata/docs/guides/guides.go | func IndependentAuthPanel -->
```go
func IndependentAuthPanel(clientFS fs.FS) *flint.Panel {
    return flint.New(flint.Config{
        Client:   flint.React,
        ClientFS: clientFS,
        BasePath: "/admin",
    }, flint.Shell(
        flint.IndependentAuth(flint.IndependentAuthConfig{
            Security: flint.AdminSecurityConfig{
                MFA: flint.MFARequired,
            },
        }),
        flint.Access(flint.AccessConfig{Administrators: true}),
    )...)
}
```

После подключения выполните миграции и создайте первого владельца из консоли:

```sh
go run . migrate
go run . flint:admin:create owner@example.test
```

## Безопасность гостевых экранов и сессий

- Сессии администраторов привязаны к собственному cookie и не пересекаются с
  пользовательской сессией сайта.
- Все гостевые экраны (вход, первичная регистрация, MFA TOTP/email, recovery-коды,
  сброс пароля, принятие приглашения) рендерятся через общий `views/app.html` и
  Inertia-компонент `GuestPage` в React/Vue.
- Чувствительные данные (CSRF-токен, QR-секрет, коды восстановления, токен
  приглашения) передаются только в приватном блоке инициализации документа и
  никогда не попадают в Inertia props или историю браузера.
- Кастомный guest-layout подключается через реестр слотов и получает только
  готовое содержимое дочернего слота (`children`), без доступа к данным формы.
- Для исходящих писем аутентификации используйте `authmail.Laravel("resend")`,
  `authmail.Laravel("ses")`, `authmail.FromConfig(smtpTransport)` (подставляет
  `MAIL_FROM_ADDRESS`/`MAIL_FROM_NAME` из конфига Laravel для явного
  нелогирующего `mail.Transport`, включая SMTP и локальный Mailpit) или
  `authmail.Transport(from, smtpTransport)`. Логирующие транспорты
  (`mail.LogTransport`) отклоняются, чтобы одноразовые коды не попадали в логи.
- Не забывайте запускать приложение через `panel.Run(options)` (или
  `panel.RunServerRuntime`): при прямом `laravel.Run` без серверного рантайма
  Flint запишет явную диагностическую ошибку и покажет её в `flint:doctor`.

## Двухфакторная аутентификация (MFA) и аварийное восстановление

Поддерживаются приложения-аутентификаторы (TOTP), коды по email и одноразовые
коды восстановления. Если администратор потерял доступ к устройству, оператор с
доступом к серверу может посмотреть список аккаунтов и сбросить MFA с
немедленным отзывом всех активных сессий:

```sh
go run . flint:admin:list
go run . flint:admin:mfa:reset staff@example.test
go run . flint:admin:password staff@example.test
```

## Подключение SSO (OIDC и AuthHub)

Внешние провайдеры вынесены в отдельные Go-модули
`github.com/assurrussa/flint/integrations/oidc` и
`github.com/assurrussa/flint/integrations/authhub`. Передайте один или несколько
провайдеров в `IndependentAuthConfig.Providers`:

```go
flint.IndependentAuthConfig{
    Security: flint.AdminSecurityConfig{MFA: flint.MFARequired},
    Providers: []flint.SSOProvider{
        {Key: "work", Label: "Корпоративный SSO", Adapter: oidcAdapter},
    },
}
```

Привязка внешнего аккаунта выполняется явно; совпадение email само по себе не
даёт доступа в панель.

## Приглашения администраторов и профили сотрудников

Выдача одноразовых приглашений поверх нативных Laravel Go Workflows,
кастомные поля профиля (`flint.ProfileFieldsFromForm`) и одноразовые коды
подтверждения (`otp`) разобраны в отдельной главе
[Приглашения, профили и OTP](admin-invitations-and-profiles.md).
