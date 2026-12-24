import { router } from '@inertiajs/react'
import { lazy, Suspense, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { SelectionForm as Form } from '../form/react/Form.tsx'
import { localizedTitle } from '../shared/locale.ts'
import { pageBack, pageShell } from '../shared/page.ts'
import { createStandaloneForm, formProps, standaloneChoices, standaloneDrafts, type StandaloneFormProps } from '../shared/standaloneForm.ts'
import { ChoicePicker } from './ChoicePicker.tsx'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useDraftGuard, useLocale } from './hooks.ts'
import { Alert, Button, PageHeader, Panel } from './primitives.tsx'
import { Shell } from './Shell.tsx'

const FieldDraft = lazy(() => import('./TranslationDraft.tsx'))

function Editor({ form, title, ...shell }: StandaloneFormProps & { title: string }) {
  const { language, t } = useLocale()
  const [editor] = useState(() => createStandaloneForm(form))
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  const drafts = standaloneDrafts({ ...shell, form }, state, editor.change)
  const container = useRef<HTMLDivElement>(null)
  useDraftGuard(state.dirty || state.busy)
  useLayoutEffect(() => {
    if (state.validation) focusFirstInvalid(container.current)
  }, [state.validation])
  useEffect(() => {
    if (state.saved) void editor.leave(router, language)
  }, [state.saved])

  return (
    <div className="flint-edit" ref={container}>
      <PageHeader title={title} back={pageBack(shell, form.back, language)} />
      <Panel>
        <Form {...formProps(form, state, t)} onChange={editor.change} onSelection={editor.change} onKeyValue={editor.change} onSubmit={editor.submit}
          renderSelection={field => <ChoicePicker {...standaloneChoices(field)} value={field.selected}
            onChange={next => { if (Array.isArray(next)) editor.change(field.key, next) }} />}>
          {drafts.length > 0 && <Suspense fallback={null}>
            {drafts.map(draft => <FieldDraft key={draft.target.key} {...draft} />)}
          </Suspense>}
          {state.message && <p role="alert" tabIndex={-1} className="flint-alert">{t(state.message)}</p>}
          {state.retryReturn ? <Alert tone="success" actions={
            <Button loading={state.leaving} onClick={() => void editor.leave(router, language)}>{t('Continue')}</Button>
          }>{t('Changes saved. Continue to return to the previous page.')}</Alert> : <footer className="flint-actions">
            <Button type="submit" icon="check" disabled={state.disabled} loading={state.busy}>
              {t(state.busy ? 'Saving changes…' : form.submit)}
            </Button>
          </footer>}
        </Form>
      </Panel>
    </div>
  )
}

export function StandaloneFormPage(props: StandaloneFormProps) {
  const { language } = useLocale()
  const title = localizedTitle(language, props.form)
  return <Shell {...pageShell(props)} title={title}><Editor key={props.form.url} {...props} title={title} /></Shell>
}
