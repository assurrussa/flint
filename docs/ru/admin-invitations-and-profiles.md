# Приглашения администраторов, профили сотрудников и OTP

Этот раздел объединяет три связанных сценария управления учётными записями:
онбординг новых администраторов через Laravel Workflows, расширение профиля
сотрудника (`ProfileEditor` и `StaffProfiles`) и одноразовые коды подтверждения
(`github.com/assurrussa/flint/otp`).

## Приглашения администраторов на Laravel Workflows

Для независимой аутентификации (`adminauth.Module`) приглашения работают
поверх нативных Laravel Go Workflows:

- **Безопасность токена:** секретное доказательство приглашения никогда не
  попадает в URL-параметры сервера или журнал workflow (передаётся через
  фрагмент браузера и проверяется по хешу).
- **Атомарное принятие:** принятие приглашения создаёт **обычного** участника
  панели (никогда не владельца и без автоматического создания активной сессии —
  сотрудник проходит стандартный вход и MFA).
- **Восстановление незавершённых приглашений:** если процесс прервался,
  запустите штатную команду Artisan (с флагом `--isolated` при работе в
  кластере с общими блокировками):

```sh
go run . flint:invitations:recover --isolated
```

## Расширение собственного профиля (`ProfileEditor` и `ProfileFieldsFromForm`)

Чтобы сотрудник мог редактировать дополнительные поля своего профиля на
`/admin/settings/profile`, опишите поля с помощью конструкторов `form.*` и
передайте конвертер `profile.FieldsFromForm(...)`:

```go
editor := &profile.Editor{
    Fields: profile.FieldsFromForm(
        form.Text("job_title", "Должность").Hint("Отображается в каталоге команды."),
        form.Text("department", "Отдел"),
    ),
    Load:     loadMyProfile,
    Validate: validateMyProfile,
    Save:     saveMyProfile,
}
```

- Для независимых аккаунтов передайте `Profile: editor` в
  `adminauth.Config`.
- Для хост-логина передайте `Editor: editor` в `profile.Module(profile.Options{...})`.
- Связывайте хранение в своей таблице с парой `(principal.Namespace, principal.Subject)`;
  ID пользователя никогда не принимается из формы.

## Каталог профилей сотрудников (`profile.StaffModule`)

Когда руководителю нужен отдельный справочник с дополнительными полями всех
сотрудников (например, должность, подразделение, внутренний телефон), подключите
модуль `profile.StaffModule(profile.StaffOptions{...})`:

- Секции полей описываются через `profile.SectionFromForm(key, title, form.Text(...), ...)`
  или `[]profile.Section`.
- Права чтения и редактирования каждого поля задаются отдельно через
  `flint.StaffFieldGrants`.
- После успешного сохранения Flint публикует событие `flint.StaffProfileUpdated`.

## Подтверждение операций по email (`flint/otp` и `authmail`)

Пакет `github.com/assurrussa/flint/otp` позволяет подтверждать критичные
действия хоста (смена контактного адреса, подтверждение реквизитов) без
подключения `IndependentAuth`:

1. Выберите транспорт через `authmail.Laravel("resend")`,
   `authmail.Laravel("ses")`, `authmail.FromConfig(smtpTransport)` (подходит и
   для локального Mailpit) или `authmail.Transport(from, smtpTransport)` —
   логирующие транспорты отклоняются.
2. Создайте outbox (`authmail.NewOTP`) и сервис (`otp.New`), указав одинаковые
   `Namespace` и `TablePrefix`, и зарегистрируйте их в `laravel.Options.Packages`.
3. Привяжите код к конкретному субъекту, получателю, назначению и SHA-256
   дайджесту параметров операции через `otp.Binding` — перехват кода для другой
   операции исключён.

Подробности — в [Admin invitations (EN)](../admin-invitations-and-profiles.md),
[Staff profiles (EN)](../admin-invitations-and-profiles.md) и [OTP (EN)](../admin-invitations-and-profiles.md).
