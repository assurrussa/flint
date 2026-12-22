import { useState, useSyncExternalStore } from 'react'

import { actionButtonView, createActionButton, type RecordActionButtonProps } from '../shared/actionButton.ts'
import { ActionDialog } from './ActionDialog.tsx'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function RecordActionButton(props: RecordActionButtonProps) {
  const { language, t } = useLocale()
  const [actions] = useState(createActionButton)
  const state = useSyncExternalStore(actions.subscribe, actions.getState)
  const view = actionButtonView(props, language, state.pending)
  const control = view?.control
  return <>
    {state.retry || view?.stale ? <span className="flint-action-retry">
      <span role="alert">{t(state.message ?? 'Refresh the list to review the changed selection.')}</span>
      <button type="button" className="flint-button flint-button-secondary" disabled={state.busy}
        onClick={() => void actions.refresh(props)}>{t('Refresh list')}</button>
    </span> : <>
      {state.message && <span role="alert">{t(state.message)}</span>}
      {control && <button type="button" className={'flint-record-action flint-button ' +
          (control.action.danger ? 'flint-button-danger' : 'flint-button-secondary')}
        disabled={state.busy || !!control.disabled} title={control.disabled} aria-label={control.label}
        data-flint-tooltip={!control.disabled && control.action.tooltip ? t(control.action.tooltip) : undefined}
        aria-description={control.disabled} aria-haspopup="dialog"
        onClick={event => actions.begin(props, event.currentTarget)}>
        {control.icon && <Icon name={control.icon} />}
        <span>{control.label}{control.disabled && <small>{control.disabled}</small>}</span>
      </button>}
    </>}
    {state.draft && <ActionDialog draft={state.draft} busy={state.busy} focusFallback={props.focusFallback}
      cancel={actions.cancel} change={actions.change} submit={() => void actions.submit(props)} />}
  </>
}
