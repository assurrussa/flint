import {
  Alert, Button, FormField, Input, PageHeader, Panel, notify, useDraftGuard, useSectionEditor,
  type PageProps, type SectionDescriptor,
} from '@assurrussa/flint-react'

export default function SessionTitle({ page, data }: PageProps<SectionDescriptor>) {
  const { state, setValue, save, resolveConflict } = useSectionEditor(data, {
    stoppedMessage: 'Reopen the session to check its current title before editing again.',
    onSaved: () => notify({ type: 'success', message: 'Session title saved.' }),
  })
  useDraftGuard(state.dirty || state.saving)
  const titleError = state.errors.title || (!state.stopped && state.phase === 'error' ? state.message || 'Check the title.' : '')

  return (
    <>
      <PageHeader
        title={page.title}
        back={page.back?.url ? { url: page.back.url, label: 'Back to sessions' } : undefined}
      />
      <Panel padded={false}>
        <form className="flint-form" onSubmit={event => { event.preventDefault(); void save() }}>
          <FormField id="session-title" label="Session title" error={titleError}>
            <Input
              id="session-title"
              value={String(state.values.title ?? '')}
              readOnly={state.stopped}
              aria-invalid={!!titleError || undefined}
              onChange={event => setValue('title', event.target.value)}
            />
          </FormField>
          {state.stopped && state.message && <Alert tone="error">{state.message}</Alert>}
          {state.conflict && (
            <Alert
              tone="warning"
              title={`Current title: ${String(state.conflict.values.title)}`}
              actions={
                <>
                  <Button variant="secondary" onClick={() => resolveConflict(false)}>Use current title</Button>
                  <Button onClick={() => resolveConflict(true)}>Keep my draft</Button>
                </>
              }
            />
          )}
          <footer className="flint-actions">
            <Button type="submit" disabled={!state.canSave} loading={state.saving}>Save title</Button>
          </footer>
        </form>
      </Panel>
    </>
  )
}
