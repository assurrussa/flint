# AI drafts in the panel

Add `github.com/assurrussa/flint/ai` when staff need help drafting text
from a saved record. The host chooses the model, the fields each provider
may receive and the tasks staff can run. Omit `ai.New` to leave the
assistant and both routes out of the panel. No MCP key or server is required.

The Laravel Go version pinned in [go.mod](../go.mod), v0.4.0, has no
built-in AI SDK. Flint accepts a Go function. Your application owns any
external client, its credentials and its data retention policy.

## Try the Starter

In the [Starter](../examples/starter/README.md), keep independent
administrator sign-in and Access enabled. The product example also needs
the demo catalog and audit history.
Set `APP_ENV=local` and `FLINT_DEMO_AI=true`, then restart the application.
The [example provider](../examples/starter/bootstrap/assistant.go) converts
a product name to uppercase locally. The demo is off by default.

Use an account with `ai.use` and permission to read and update products.
Open **Assistant**, choose **Uppercase product name** and enter the ID of
a product whose name contains lowercase letters. Select **Generate draft**.
Close the dialog to discard the suggestion or choose **Confirm changes**
to save it. Reopen the product to check the result.

In a saved product, select **Translate saved text** beside **Product (EN)**.
The example prefixes the saved name with `Sample (en)` so you can test
the workflow offline. Edit the preview or cancel it. **Use draft** puts
the suggestion into the field. The ordinary section save checks the
revision and persists the translation. Editing either field drops a
pending suggestion and preserves your input.

### Draft text for a personal post

With **My posts** enabled, save a post and reopen it. Use the number in
the edit URL as the record ID in **Assistant**. Choose the translation,
summary or tag task for `my-posts / body`. This local example adds a
sample language prefix, shortens the saved text or returns its first
three words. Copy any text you want to keep into the form. Closing the
dialog leaves your edits intact. The assistant cannot save these drafts.

The [Starter source](../examples/starter/bootstrap/assistant.go) registers
an `ai.Section` with its own read permission and a host-owned `MCPSection`.
The read callback checks the author and returns the saved body and revision.
Flint checks the permission, record and revision again before showing a
draft. The external [MCP](mcp.md) section still exposes only IDs and titles.
An application can enable the personal post example without the catalog.

## Add a translation task to your application

Start with a [model resource](resources.md) named `products` that exposes
a readable text field named `name` on the detail page. Enable
[Access](access.md) and grant the employee `ai.use` and permission to
read the product. The resource scope still limits which records they can use.

This test provider returns fixed text so you can inspect the workflow
without sending data to an external service. Import `context`,
`github.com/assurrussa/flint/ai` and `github.com/assurrussa/flint/resource`.
Append the module to the existing slice passed to `flint.New`.

```go
demo := ai.Provider("local-test", func(ctx context.Context, in ai.Input) (string, error) {
    if in.Task != "translate" || in.Locale != "en" {
        return "", resource.ErrInvalidQuery
    }
    return "Desk lamp", ctx.Err()
}).Allow("products", "name")

modules = append(modules, ai.New(ai.Config{
    Providers: []ai.ProviderConfig{demo},
    Tools:     []ai.Tool{ai.Translate("products", "name", "en")},
    Authorize: func(_ context.Context, _ ai.Tool, id string) error {
        if id != "" && id != "1" {
            return resource.ErrForbidden
        }
        return nil
    },
}))
```

During tool discovery, `Authorize` and `When` receive an empty record ID.
Return a denial to hide the tool. The panel also checks the employee's
list grant and, for a reviewed edit, their update grant. A draft request
always carries a nonempty ID and runs the record policy again.

In React or Vue, open **Assistant** in the header. Select the translation
task, enter the ID of product `1`, choose `en` and click **Generate draft**.
The product must have a nonblank name. The assistant displays “Desk lamp”.
Reopen the product to check that the original name is intact. To save the
translation, copy the draft into the [English input](translations.md)
and save the form. Product `2` fails the example policy before the
provider runs.

## Decide what leaves the application

Replace the example ID check with a host policy for the current employee,
tool and record. The panel sends the list of configured tools to employees
with `ai.use`. The server checks access to the selected record separately.

- Each provider starts with no allowed fields. Call `.Allow(resource, fields...)`
  on each provider that may process the source. A provider allowed to read a
  title has no implicit access to the body. Use
  `.When(func(context.Context, ai.Tool, string) bool)` to narrow the
  declared fields further based on the administrator's current settings.
  The host owns those settings. Flint checks the callback both before and
  after the call, including for a fallback provider.
- Flint passes only `Input.Task`, `Input.Locale` and `Input.Text`. The model
  context carries cancellation and deadlines. Request values, credentials
  and record IDs are excluded. The source text itself can contain personal
  data, so review it before enabling a provider.
- Providers run in declaration order. An error or invalid output lets the
  next allowed provider receive the same input. All attempts share a
  45-second timeout. Source and output must be nonblank, valid UTF-8 and at
  most 32,768 bytes each.
- Flint checks authorization and rereads the source before each attempt
  and after a successful response. If the source changes, request a fresh
  draft.

## Allow a reviewed change

For an editable name, add `ai.Action("products", "name", "rewrite").Review()`
to `Tools` and implement the `rewrite` task in an allowed provider.
Without `.Review()` the result stays a draft. Translation and
`suggest-tags` always produce drafts. Registration rejects `.Review()`
for either task.

Reviewed changes require update permission, a revision column and
[record history](resource-history.md) with the field recorded and unmasked.
Use a non-nullable, editable text field on the application connection.
The resource must have unconditional history and no reactive form or
repeaters. Each resource, field and task combination must be unique.

**Generate draft** posts to `/ai/draft` under the configured panel prefix.
When a rewrite changes the value, the assistant shows the old and new text.
**Confirm changes** posts the selected tool, ID, text, version and explicit
confirmation to `/ai/confirm`. The server checks the submitted change and
current permissions again. Confirmation does not call the provider. A stale
version returns HTTP 409. Reopen the record before generating another draft.

The [panel integration test](../ai_integration_test.go) covers a denied
record, permission revocation before confirmation and a repeated confirmation.
