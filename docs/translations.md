# Translated resource fields

An employee can use the panel in English while editing both Russian and
English product names. Configure the interface language once per panel.
Choose the stored languages separately for each model resource.

## Translate interface labels

Add `flint.Locale()` to the shell and run the host migrations to store
each employee's preference. Flint includes English and Russian. To choose
the default and translate application labels, pass
[`flint.LocaleOptions`](workspace.md#switch-language-and-choose-light-or-dark-mode)
to the same module. Use the exact strings as keys in `Messages`. For a
regional code, Flint merges the base language messages first and then
applies any regional overrides.

The [pinned Laravel Go v0.4.0](../go.mod) has no `lang` package. The
locale module and the content fields below work with the embedded React
and Vue clients. Neither requires an external translation provider.

## Store a second product name

The host owns the database migration and the Laravel model. In the
editable Starter catalog, the model has `Name` and `NameEnglish` string
fields. The [migration](../examples/starter/database/migrations/migrations.go)
adds `name_english` with an empty default. Existing names remain in `name`.

For the same setup in [your own product resource](resources.md), import
`github.com/assurrussa/flint` and `github.com/assurrussa/flint/resource/fields`.
Declare the field before constructing the resource and use `name` in its
`Fields` list in place of the previous name declaration.

```go
name := fields.Text("name", "Product", fields.Editable(),
    fields.Required(), fields.FallbackLocale("ru"))
```

Set `Translations` on the existing `flint.ModelOptions[Product]` before
passing it to `flint.Model`. Keep the application's scope and policy.

```go
options.Translations = flint.Translations(func(key, locale string) string {
    if key == "name" && locale == "en" {
        return "name_english"
    }
    return ""
}, "ru", "en")
```

The first locale uses the original field and column. For each additional
locale, Flint calls the mapping with the public field key and locale.
The resource requires at least two distinct locale codes and a mapped
column for each additional language. In this example the form submits
`name` and `name_en`. The server maps `name_en` to `name_english`.
For a regional code such as `pt-BR`, the form suffix is `_pt_br`.

Choose a readable `fields.Text` or `fields.Textarea` without a custom
component, slug, upload or conditional presentation rule. The extra inputs
inherit the field's create and update settings and length limit. They stay
hidden on the index and detail pages. Without the model's `Translations`
mapping, the resource keeps its original field list.

## Choose how to handle missing text

Use one of these options on each translated field. Each option enables
translations for that field.

| Option | Behavior |
| --- | --- |
| `fields.ShowMissing()` or `fields.Translatable()` | An empty translation shows **Translation missing**. |
| `fields.FallbackLocale("ru")` | The empty English input shows the Russian value as a hint when the form has that value. Saving leaves the English value empty. |
| `fields.RequiredLocales("ru", "en")` | The server requires a value in both languages. List only the languages that must be filled in. |

`fields.Required()` on the original field still applies to the first
language. Fallback text never satisfies a required input. For an optional
[AI translation draft](ai.md), allow the provider to read the original
field and select the target language in the assistant.

## Check the Starter

Run the Starter migrations and open an editable product in the
[demo catalog](../examples/starter/bootstrap/catalog.go). Clear **Product (EN)**
and verify the original appears as a hint. Save, reopen and check that
English remains empty. Enter a different English name and save the name
section. Change only the price and save that section. Reopening the product
should show both stored names unchanged. The [browser scenario](../examples/starter/web/tests/sections.spec.js)
also checks that a price update omits `name_en`.
