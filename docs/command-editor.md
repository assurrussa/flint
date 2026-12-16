# Confirm a server command

Use `useCommandEditor` for an action whose consequences must be shown
before the user approves them. For independent editable fields, see
[section drafts](resource-forms.md#independent-drafts-on-a-custom-page).

In React and Vue, the host provides two handlers. Here `api` is the
application’s own transport. Each method returns `{ status, data }`.

```ts
const command = useCommandEditor({ quantity: 1 }, {
  preview: ({ values, signal }) => api.preview(values, signal),
  apply: ({ values, version, requestId, signal }) =>
    api.apply({ values, version, requestId }, signal),
})
```

1. Update inputs with `command.setValue('quantity', 2)`. Call
   `command.preview()` on user request. Preview must have no side effects.
   A 2xx response must include a nonempty text `summary` and opaque string
   `version`. Render `state.confirmation.summary` as text when available.
2. Only the user's explicit confirmation calls `command.confirm()`.
   Editing invalidates the preview and cancels an outstanding preview.
   Apply uses the approved immutable values, version and a new request ID.
   Inputs are locked while applying. Disable submit controls while
   `state.busy` and show completion only when `state.applied` is true.
   A successful apply must return a 2xx status with `{ applied: true }`.
3. Render `state.errors` for 422 field errors and `state.message` for
   general problems. Show access failures using `state.denied`. A 409
   sets `state.phase` to `conflict`. Review fresh data and preview again
   before asking the user for approval.

React reads `command.state` directly. Vue reads `command.state.value` in
script. Combine dirty and busy flags in the page's single `useDraftGuard`.
Mount a separate editor for each target. Use `reset(freshValues)` to
replace a draft when switching inputs. A pending apply blocks reset.

## Unknown results and retries

A lost response, 5xx or incomplete success leaves the write in
`phase === 'unknown'`. The operation might have committed. Check the
authoritative record before reopening the editor. Leaving the page
discards the in-memory request ID.

Enable `idempotent: true` only if the server durably deduplicates repeated
requests for the same actor, target, operation and request ID, verifies
the exact payload and returns the committed result for duplicates.
When `state.canRetry` is true, a dedicated retry button may call
`command.retry()`. It reuses the original values, version and request ID
with a fresh abort signal. Keep the transport and target fixed and avoid
adding new body fields on retry. A rejected retry keeps the original key
and the editor locked until the original outcome is known. There is no
automatic retry.

The server owns access checks, validation, concurrency checks, atomic
writes and side effects. On apply, check authorization again and verify
that the approved preview covers these inputs at the current version.
An abort signal cannot undo a committed operation.
