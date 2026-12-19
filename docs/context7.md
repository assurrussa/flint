# Use Flint with Context7

Give your coding assistant the library ID [`/assurrussa/flint`](https://context7.com/assurrussa/flint).
It identifies the Laravel Go panel published as `github.com/assurrussa/flint`.
You can ask for installation steps, examples and API declarations before
you have an application running.

## Connect an assistant

Use the [Context7 setup for your client](https://context7.com/docs/overview).
The hosted MCP server is `https://mcp.context7.com/mcp`. For example, if
you use Codex, the [Context7 setup command](https://context7.com/docs/clients/codex)
opens a sign-in flow and updates the local client configuration and agent instructions.

```sh
npx ctx7 setup --codex
```

If you already use Context7, keep that connection. Verify that the client
lists `resolve-library-id` and `query-docs`. The panel and the Laravel
application need no Context7 configuration. Keep API credentials in the
client's secret store or environment. Never include an API key, a session
cookie or private record data in a prompt.

## Ask for a specific change

Start with the task and name the part of the application you want to keep.
Here is a request for the [posts walkthrough](standalone-forms.md).

```text
Use Context7 /assurrussa/flint for Laravel Go.
Show a standalone form for editing a post under /office.
I already have a PATCH handler that validates a typed request and calls
a use case. Register that handler and show how field errors reach the form.
Cite the Flint guide and verify the Go signature.
```

A useful answer should use [`flint.RenderForm`](../reference/go/flint.md#renderform)
with a panel-relative destination. The existing Laravel Go handler still
[validates the request](requests.md) and authorizes the write. Registering
a model resource is optional. Compare the example with the
[starter routes](../examples/starter/bootstrap/posts.go) and
[HTTP handlers](../examples/starter/posts/handlers.go).

| Ask about one decision | Check the answer against |
| --- | --- |
| Can staff reuse the site's login under `/office`? | [Staff policy and session](host-application.md) |
| How do I hide an editor but keep its breadcrumb? | [Child destinations](navigation.md#keep-a-detail-page-out-of-the-sidebar) |
| How do I show row actions in a standalone grid? | [Grid actions](grids.md) |
| How do I let users preview a role safely? | [Read-only role preview](access.md#optional-role-preview) |
| Which imports work in a custom Vue component? | [Vue exports](../reference/sdk/vue.md) |

When calling the tools directly, resolve **Flint for Laravel Go** and check
the module path in the description. Then call `query-docs` with the
returned `libraryId` and one specific question. A qualified identifier
such as `flint.RenderGrid` can help with a broad term like “table”.

## Choose a question

Choose a topic and an answer language. The card shows the question in
that language. **Copy prompt** includes the library ID, an English search
and your preferred answer language. **Read** opens the corresponding
guide directly. These controls work without a Context7 account.

<details lang="ru">
<summary>Как получить ответ на русском языке</summary>

Выберите тему и язык **Russian**. Под списком появится вопрос по-русски.
Кнопка **Copy prompt** копирует английский запрос для поиска и просьбу
ответить на русском. По ссылке рядом можно открыть пример в руководстве
и развернуть короткое пояснение на русском.

</details>

For your own search, name the screen and the operation. For instance, ask how the
**My posts** handlers declare edit, trash and restore icons on a grid row.
Compare the result with [the row actions in the guide](grids.md#offer-row-actions).

<!-- demo: context7 -->
![Prompt for finding edit and trash icons on post rows](context7-questions.png)

## Match the installed version

From the host module directory, check what the application actually builds.

```sh
go list -m github.com/assurrussa/flint go.laravel.com
go doc github.com/assurrussa/flint.RenderForm
```

Context7 indexes the public documentation from `main`. The index updates
asynchronously. An older application may have a different signature.
Compare the retrieved source with the [installation revision](installation.md#install-the-go-module)
and the [upgrade guide](upgrading.md). On the documentation site, change
the edition in the top bar to read a fixed snapshot. A website snapshot
does not register a version in Context7.

## Choose what the assistant may see

| Goal | Tool | Data available |
| --- | --- | --- |
| Understand the public Flint API | [Context7](https://context7.com/assurrussa/flint) | Published guides, examples and reference material |
| Inspect the pages and components registered by a specific application | [Developer MCP](developer-mcp.md) | Application metadata through `flint:mcp-dev` |
| Read permitted records as an employee | [Local record tools](mcp.md) or [Remote MCP](remote-mcp.md) | Host-authorized data with separate credentials and consent |

## Work without a live index

If a lookup fails or the result is stale, open the relevant guide on the
[documentation site](https://assurrussa.github.io/flint/). Choose **Copy for AI**
to copy its Markdown with absolute links. **Markdown** opens the same text
if clipboard access is unavailable.

An assistant with URL access can start from the
[chapter list](https://assurrussa.github.io/flint/llms.txt) and fetch
individual pages. The [complete manual](https://assurrussa.github.io/flint/llms-full.txt)
is also available for indexing. Prefer the smallest relevant chapter for
a conversation with limited context.
