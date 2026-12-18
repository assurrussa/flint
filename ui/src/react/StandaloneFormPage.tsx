import { router } from '@inertiajs/react'
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { Form } from '../form/react/Form.tsx'
import { createStandaloneForm, formBack, leaveSavedForm, type StandaloneForm, type StandaloneFormProps } from '../shared/standaloneForm.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useDraftGuard, useLocale } from './hooks.ts'
import { Button, PageHeader, Panel } from './primitives.tsx'
import { Shell } from './Shell.tsx'

function Editor({ form }: { form: StandaloneForm }) {
  const { language, t } = useLocale()
  const [editor] = useState(() => createStandaloneForm(form))
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const container = useRef<HTMLDivElement>(null)
  useDraftGuard(state.dirty || state.busy)
  useLayoutEffect(() => {
    if (state.validation) focusFirstInvalid(container.current)
  }, [state.validation])
  useEffect(() => {
    if (state.saved) leaveSavedForm(router, form, language)
  }, [state.saved])

  return (
    <div className="flint-edit" ref={container}>
      <PageHeader title={form.title} back={formBack(form, language)} />
      <Panel>
        <Form fields={form.fields} values={state.values} errors={state.errors} disabled={state.disabled}
          onChange={editor.change} onSubmit={editor.submit}>
          {state.message && <p role="alert" tabIndex={-1} className="flint-alert">{t(state.message)}</p>}
          <footer className="flint-actions">
            <Button type="submit" icon="check" disabled={state.disabled} loading={state.busy}>
              {t(state.busy ? 'Saving changes…' : form.submit)}
            </Button>
          </footer>
        </Form>
      </Panel>
    </div>
  )
}

export function StandaloneFormPage({ form, ...shell }: StandaloneFormProps) {
  return <Shell {...shell} title={form.title}><Editor key={form.url} form={form} /></Shell>
}
