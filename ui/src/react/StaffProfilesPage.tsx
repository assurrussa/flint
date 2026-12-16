import { router } from '@inertiajs/react'
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type FormEvent } from 'react'

import { localized } from '../shared/locale.ts'
import {
  createStaffProfileEditor,
  type StaffProfilesPageProps,
} from '../shared/staffProfiles.ts'
import '../shared/staffProfiles.css'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useLocale } from './locale.ts'
import { Alert, Badge, Button, Drawer, FormField, PageHeader, Panel } from './primitives.tsx'
import { Shell } from './Shell.tsx'

export function StaffProfilesPage(props: StaffProfilesPageProps) {
  const { language, t } = useLocale()
  const title = localized(language, props.title, props.titles)
  const [searchInput, setSearchInput] = useState(props.search ?? '')
  const drawerBodyRef = useRef<HTMLFormElement>(null)

  useEffect(() => {
    setSearchInput(props.search ?? '')
  }, [props.search])

  const editor = useMemo(
    () => createStaffProfileEditor(props.listUrl, {
      onSaved: () => router.reload({ only: ['staff'] }),
      onAccessChanged: () => router.reload({ only: ['staff'] }),
    }),
    [props.listUrl],
  )
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  useEffect(() => () => editor.dispose(), [editor])

  useEffect(() => {
    if (state.write.validation > 0) {
      focusFirstInvalid(drawerBodyRef.current)
    }
  }, [state.write.validation])

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const params = new URLSearchParams()
    if (searchInput.trim()) params.set('search', searchInput.trim())
    const target = params.size ? `${props.listUrl}?${params}` : props.listUrl
    router.get(target, {}, { preserveState: true })
  }

  function goToPage(page: number) {
    const params = new URLSearchParams()
    if (props.search) params.set('search', props.search)
    if (page > 1) params.set('page', String(page))
    const target = params.size ? `${props.listUrl}?${params}` : props.listUrl
    router.get(target, {}, { preserveState: true })
  }

  function submitEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void editor.save()
  }

  const fieldMap = useMemo(() => new Map(props.fields.map(f => [f.key, f])), [props.fields])
  const editableSet = new Set(state.editable)
  const readOnlyKeys = state.readable.filter(key => !editableSet.has(key))
  const totalPages = Math.max(1, Math.ceil((props.staff.total || 0) / Math.max(1, props.staff.pageSize || 25)))

  return (
    <Shell {...props} title={title} active={props.listUrl}>
      <PageHeader
        title={title}
        actions={props.adminDirectoryUrl ? (
          <a className="flint-button flint-button-secondary" href={props.adminDirectoryUrl} data-staff-admin-link="">
            {t('Administrators')}
          </a>
        ) : undefined}
      />
      <Panel>
        <div className="flint-staff-toolbar">
          <form className="flint-staff-search" role="search" onSubmit={submitSearch}>
            <input
              type="search"
              name="search"
              aria-label={t('Search staff')}
              placeholder={t('Search staff')}
              value={searchInput}
              onChange={event => setSearchInput(event.currentTarget.value)}
            />
            <Button variant="secondary" type="submit">{t('Search')}</Button>
            {props.search && (
              <Button
                variant="secondary"
                onClick={() => {
                  setSearchInput('')
                  router.get(props.listUrl, {}, { preserveState: true })
                }}
              >
                {t('Clear search')}
              </Button>
            )}
          </form>
          <Badge tone="neutral">{t('Employees: {count}', { count: props.staff.total })}</Badge>
        </div>

        <div className="flint-table-wrap">
          <table className="flint-table" data-staff-table="">
            <thead>
              <tr>
                <th scope="col">{t('Employee')}</th>
                {props.fields.map(field => (
                  <th key={field.key} scope="col">{localized(language, field.label, field.labels)}</th>
                ))}
                <th scope="col">{t('Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {props.staff.items.length === 0 ? (
                <tr>
                  <td colSpan={props.fields.length + 2}>{t('No staff members found.')}</td>
                </tr>
              ) : props.staff.items.map(item => (
                <tr key={item.id} data-staff-row={item.id}>
                  <th scope="row">
                    <span className="flint-staff-name">{item.name}</span>
                    {item.subtitle && <span className="flint-staff-subtitle">{item.subtitle}</span>}
                  </th>
                  {props.fields.map(field => (
                    <td key={field.key}>{item.values?.[field.key] || '—'}</td>
                  ))}
                  <td>
                    <Button
                      variant="secondary"
                      data-staff-open={item.id}
                      onClick={() => void editor.openProfile(item.id)}
                    >
                      {item.editable ? t('Edit') : t('View')}
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {totalPages > 1 && (
          <div className="flint-staff-footer">
            <Button
              variant="secondary"
              disabled={props.staff.page <= 1}
              onClick={() => goToPage(props.staff.page - 1)}
            >
              {t('Previous')}
            </Button>
            <span>{props.staff.page} / {totalPages}</span>
            <Button
              variant="secondary"
              disabled={props.staff.page >= totalPages}
              onClick={() => goToPage(props.staff.page + 1)}
            >
              {t('Next')}
            </Button>
          </div>
        )}
      </Panel>

      <Drawer
        open={state.open}
        title={state.record?.name ?? t('Employee profile')}
        size="md"
        onClose={() => editor.close()}
        actions={state.record && state.saveUrl ? (
          <>
            <Button variant="secondary" disabled={state.write.busy} onClick={() => editor.close()}>
              {t('Cancel')}
            </Button>
            <Button
              variant="primary"
              loading={state.write.phase === 'saving'}
              disabled={!state.hasChanges || state.write.busy || state.write.phase === 'unknown' || !!state.write.conflict}
              data-staff-save=""
              onClick={() => void editor.save()}
            >
              {t('Save profile')}
            </Button>
          </>
        ) : undefined}
      >
        {state.loading && <p>{t('Loading…')}</p>}
        {state.loadError && <Alert tone="error">{t(state.loadError)}</Alert>}
        {state.write.phase === 'unknown' && (
          <Alert
            tone="danger"
            actions={(
              <Button variant="secondary" onClick={() => void editor.reloadAfterUnknown()}>
                {t('Reload current profile')}
              </Button>
            )}
          >
            {t('The result could not be confirmed. Check the record before retrying.')}
          </Alert>
        )}
        {state.write.phase === 'error' && state.write.message && (
          <Alert tone="error">{t(state.write.message)}</Alert>
        )}
        {state.write.conflict && (
          <Alert
            tone="warning"
            title={t('This staff profile changed since you opened it.')}
            actions={(
              <>
                <Button variant="primary" data-staff-conflict-keep="" onClick={() => editor.resolveConflict(true)}>
                  {t('Apply draft to current revision')}
                </Button>
                <Button variant="secondary" data-staff-conflict-reload="" onClick={() => editor.resolveConflict(false)}>
                  {t('Reload current profile')}
                </Button>
              </>
            )}
          >
            <p>{t('Review the latest values before saving again.')}</p>
          </Alert>
        )}
        {state.record && (
          <form ref={drawerBodyRef} className="flint-staff-form" onSubmit={submitEdit} data-staff-form="">
            {state.record.subtitle && <p className="flint-staff-subtitle">{state.record.subtitle}</p>}
            {readOnlyKeys.length > 0 && (
              <dl className="flint-staff-readonly-list">
                {readOnlyKeys.map(key => {
                  const field = fieldMap.get(key)
                  if (!field) return null
                  return (
                    <div key={key}>
                      <dt>{localized(language, field.label, field.labels)}</dt>
                      <dd>{state.record?.values[key] || '—'}</dd>
                    </div>
                  )
                })}
              </dl>
            )}
            {state.editable.map(key => {
              const field = fieldMap.get(key)
              if (!field) return null
              const id = `staff-field-${key}`
              const err = state.write.errors[key]
              return (
                <FormField
                  key={key}
                  id={id}
                  label={localized(language, field.label, field.labels)}
                  required={field.required}
                  error={err}
                >
                  <input
                    id={id}
                    type="text"
                    disabled={state.write.busy || state.write.phase === 'unknown'}
                    aria-invalid={err ? 'true' : undefined}
                    value={state.draft[key] ?? ''}
                    onChange={event => editor.setField(key, event.currentTarget.value)}
                  />
                </FormField>
              )
            })}
          </form>
        )}
      </Drawer>
    </Shell>
  )
}
