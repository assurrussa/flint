import type { Router } from '@inertiajs/core'
import { csrfToken } from './csrf.ts'

export interface InvitationSettingsScreen {
  recovery: boolean
  action: string
  rowAction: string
  back: string
  backLabel?: string
  rows: Array<{ id: string; email: string }>
  unavailable: boolean
}

export function invitationLabels(recovery: boolean) {
  return {
    title: recovery ? 'Recover invitation workflows' : 'Invite an administrator',
    list: recovery ? 'Recover invitation workflows' : 'Resend an invitation',
    rowAction: recovery ? 'Recover workflow start' : 'Resend invitation email',
    empty: recovery ? 'No invitation workflows are available for recovery.' : 'No invitations are available to resend.',
  }
}

export function postInvitation(router: Pick<Router, 'post'>, form: HTMLFormElement, key: 'email' | 'id', done: () => void) {
  const value = new FormData(form).get(key)
  if (typeof value !== 'string') {
    done()
    return
  }
  router.post(form.action, { [key]: value }, {
    headers: { 'X-CSRF-TOKEN': csrfToken() },
    preserveScroll: true,
    onFinish: done,
  })
}
