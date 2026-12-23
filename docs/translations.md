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

On [Laravel Go v0.5.0](../go.mod), Flint integrates with the native
`go.laravel.com/lang` package so application JSON catalogs (`lang/ru.json`,
`lang/en.json`, and other locales) resolve resource titles, field labels,
tabs, sections, and navigation items automatically. Explicit keys in
`flint.LocaleOptions.Messages` take precedence over both `lang/*.json` and the
built-in English/Russian catalogs, and neither requires an external translation
provider.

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
inherit the field's create and update settings and length limit. The list
and detail preview show one value in the original column. Both respect its
visibility. Without the model's `Translations` mapping, the resource keeps
its original field list.

## Switch the content language

Use **Record language** on the list, in a preview or in an editor. The
first configured language is selected when you open the page. The list and
preview share a selection. Switching the content language keeps unsaved
edits in the form and leaves the panel language unchanged. Shared fields
such as price stay visible. Switching languages never calls a provider.

![Editing the English name of a product in React with a separate price section](record-language-react.png)

The list still uses the host's original filters and sort order. Inline
editing of a source column is available in the original language only.
Use the editor to change another language. When defining a custom layout,
put the language keys together, for example `[]string{"name", "name_en"}`
in the same independently saved section. The server checks that section's
snapshot, including both language versions. A competing edit requires an
explicit decision before retrying.

## Choose how to handle missing text

Use one of these options on each translated field. Each option enables
translations for that field.

| Option | Behavior |
| --- | --- |
| `fields.ShowMissing()` or `fields.Translatable()` | An empty translation shows **Translation missing**. |
| `fields.FallbackLocale("ru")` | The list and preview label an available Russian original with **· RU**. The empty English input shows it as a hint. If the original is unavailable, the translation appears missing. Saving leaves the English value empty. |
| `fields.RequiredLocales("ru", "en")` | The server requires a value in both languages on a full save, including edits to older records. The editor opens the language with the first error. List only the languages that must be filled in. |

`fields.Required()` on the original field still applies to the first
language. An independent price patch does not fill or require an unrelated
translation. The host's validation rules still apply to the resulting row.
Fallback text never satisfies a required input. For an optional
[AI translation draft](ai.md), allow the provider to read the original
field and select the target language in the assistant.

## Check the Starter

Run the Starter migrations and open an editable product in the
[demo catalog](../examples/starter/bootstrap/catalog.go). Select **EN**
in **Record language**. Clear **Product (EN)**
and verify the original appears as a hint. Save, reopen and check that
English remains empty. Enter a different English name and save the name
section. Change only the price and save that section. Reopening the product
should show both stored names unchanged. The [browser scenario](../examples/starter/web/tests/sections.spec.js)
also checks that a price update omits `name_en`. With the test databases
configured, `make test-browser-sections-matrix` exercises both clients
against all three databases. Separate temporary SQLite runs cover each
missing-translation rule with AI disabled.
