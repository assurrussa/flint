import { useState, useSyncExternalStore } from 'react'

import {
  accessURL, assignmentChange, assignmentKey, createAccessEditor, memberChange,
  principalKey, principalLabel, roleChange, rolePermissionState, type AccessData, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function AccessPage(props: ShellProps & { accessData: AccessData }) {
  const { t } = useLocale()
  return (
    <Shell {...props} title={t('Access')} active={accessURL}>
      <AccessEditor key={props.accessData.snapshot.generation} initial={props.accessData} />
    </Shell>
  )
}

function AccessEditor({ initial }: { initial: AccessData }) {
  const { t } = useLocale()
  const [editor] = useState(() => createAccessEditor(initial))
  const { data, busy, stale, message, version } = useSyncExternalStore(editor.subscribe, editor.getState)
  return (
    <>
      <header className="flint-heading">
        <h1>{t('Access')}</h1>
        <button className="flint-button flint-button-secondary" type="button" disabled={busy}
          onClick={() => void editor.refresh()}>{t('Refresh')}</button>
      </header>
      {message && <p className={message.kind === 'error' ? 'flint-alert' : undefined}
        role={message.kind === 'error' ? 'alert' : 'status'}>{t(message.text)}</p>}
      {!data.writable && <p>{t('The access provider is read-only.')}</p>}
      <AccessLists key={version} data={data} disabled={busy || stale} editor={editor} />
    </>
  )
}

type ListsProps = { data: AccessData; disabled: boolean; editor: ReturnType<typeof createAccessEditor> }

function AccessLists({ data, disabled, editor }: ListsProps) {
  const { t } = useLocale()
  const [editingRole, setEditingRole] = useState<AccessRole>()
  const { writable, snapshot } = data
  const permissions = data.permissions ?? []
  const { preserved: preservedPermissions, retired: retiredPermissions } = rolePermissionState(editingRole, data)
  const members = snapshot.members ?? []
  const roles = snapshot.roles ?? []
  const assignments = snapshot.assignments ?? []
  const roleNames = new Map(roles.map(role => [role.id, role.name]))
  return (
    <div className="flint-access">
      <section className="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{t('Members')}</h2>
        {members.length === 0 ? <p>{t('No members.')}</p> : <ul>
          {members.map(member => (
            <li key={principalKey(member)}>
              <span>{principalLabel(member)}</span>
              {writable && <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                onClick={event => void editor.remove({ operation: 'remove_member', principal: member }, {
                  title: t('Remove membership for {name}?', { name: principalLabel(member) }),
                  danger: true, confirmLabel: t('Remove membership'), trigger: event.currentTarget,
                })}>{t('Remove membership')}</button>}
            </li>
          ))}
        </ul>}
        {writable && <form onSubmit={event => {
          event.preventDefault()
          void editor.submit(memberChange(new FormData(event.currentTarget)))
        }}>
          <fieldset disabled={disabled}>
            <div className="flint-access-fields">
              <div className="flint-field">
                <label htmlFor="access-namespace">{t('Member namespace')}</label>
                <input id="access-namespace" name="namespace" required />
              </div>
              <div className="flint-field">
                <label htmlFor="access-subject">{t('Member subject')}</label>
                <input id="access-subject" name="subject" required />
              </div>
            </div>
            <div><button className="flint-button" type="submit">{t('Add member')}</button></div>
          </fieldset>
        </form>}
      </section>
      <section className="flint-panel flint-section" aria-labelledby="access-roles">
        <h2 id="access-roles">{t('Roles')}</h2>
        {roles.length === 0 ? <p>{t('No roles.')}</p> : <ul>
          {roles.map(role => (
            <li key={role.id}>
              <span>
                {role.name} <code>{role.id}</code>
                <small>{role.permissions?.length ? role.permissions.join(', ') : t('No permissions.')}</small>
              </span>
              {writable && <div className="flint-actions">
                <button className="flint-button flint-button-secondary" type="button" disabled={disabled}
                  onClick={() => setEditingRole(role)}>{t('Edit')}</button>
                <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                  onClick={event => void editor.remove({ operation: 'delete_role', role }, {
                    title: t('Delete “{name}”?', { name: role.name }), danger: true,
                    confirmLabel: t('Delete'), trigger: event.currentTarget,
                  })}>{t('Delete')}</button>
              </div>}
            </li>
          ))}
        </ul>}
        {writable && <form key={editingRole?.id ?? ''} onSubmit={event => {
          event.preventDefault()
          void editor.submit(roleChange(new FormData(event.currentTarget), editingRole))
        }}>
          <fieldset disabled={disabled}>
            <legend>{t(editingRole ? 'Edit role' : 'Create role')}</legend>
            <div className="flint-access-fields">
              <div className="flint-field">
                <label htmlFor="access-role-id">{t('Role ID')}</label>
                <input id="access-role-id" name="roleId" defaultValue={editingRole?.id} readOnly={!!editingRole} required />
              </div>
              <div className="flint-field">
                <label htmlFor="access-role-name">{t('Role name')}</label>
                <input id="access-role-name" name="roleName" defaultValue={editingRole?.name} required />
              </div>
            </div>
            <fieldset className="flint-access-permissions">
              <legend>{t('Permissions')}</legend>
              {permissions.map(permission => (
                <label key={permission}>
                  <input name="permission" type="checkbox" value={permission}
                    defaultChecked={editingRole?.permissions?.includes(permission)} />
                  {permission}
                </label>
              ))}
            </fieldset>
            {preservedPermissions.length > 0 && <small>
              {t('Preserved permissions')}: {preservedPermissions.join(', ')}
              {preservedPermissions.map(permission => <input key={permission} type="hidden" name="permission" value={permission} />)}
            </small>}
            {retiredPermissions.length > 0 && <small>
              {t('Saving removes these retired permissions')}: {retiredPermissions.join(', ')}
            </small>}
            <div className="flint-actions">
              <button className="flint-button" type="submit">{t('Save')}</button>
              {editingRole && <button className="flint-button flint-button-secondary" type="button"
                onClick={() => setEditingRole(undefined)}>{t('Cancel')}</button>}
            </div>
          </fieldset>
        </form>}
      </section>
      <section className="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{t('Assigned roles')}</h2>
        {assignments.length === 0 ? <p>{t('No role assignments.')}</p> : <ul>
          {assignments.map(assignment => {
            const name = principalLabel(assignment.principal)
            const role = roleNames.get(assignment.roleId) ?? assignment.roleId
            const scope = assignment.scope.kind
              ? assignment.scope.kind + '/' + assignment.scope.id : t('Entire panel')
            return (
              <li key={assignmentKey(assignment)}>
                <span>{name}<small>{role} · {scope}</small></span>
                {writable && <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                  onClick={event => void editor.remove({ operation: 'revoke_role', assignment }, {
                    title: t('Revoke {role} from {name} in {scope}?', { role, name, scope }),
                    danger: true, confirmLabel: t('Revoke role'), trigger: event.currentTarget,
                  })}>{t('Revoke role')}</button>}
              </li>
            )
          })}
        </ul>}
        {writable && members.length !== 0 && roles.length !== 0 && <form onSubmit={event => {
          event.preventDefault()
          void editor.submit(assignmentChange(new FormData(event.currentTarget), members))
        }}>
          <fieldset disabled={disabled}>
            <div className="flint-access-fields">
              <div className="flint-field">
                <label htmlFor="access-assignment-member">{t('Member')}</label>
                <select id="access-assignment-member" name="principal" defaultValue="" required>
                  <option value="" disabled>—</option>
                  {members.map(member => <option key={principalKey(member)} value={principalKey(member)}>{principalLabel(member)}</option>)}
                </select>
              </div>
              <div className="flint-field">
                <label htmlFor="access-assignment-role">{t('Role')}</label>
                <select id="access-assignment-role" name="role" defaultValue="" required>
                  <option value="" disabled>—</option>
                  {roles.map(role => <option key={role.id} value={role.id}>{role.name} ({role.id})</option>)}
                </select>
              </div>
              <div className="flint-field">
                <label htmlFor="access-scope-kind">{t('Scope kind')}</label>
                <input id="access-scope-kind" name="scopeKind" aria-describedby="access-scope-help" />
              </div>
              <div className="flint-field">
                <label htmlFor="access-scope-id">{t('Scope ID')}</label>
                <input id="access-scope-id" name="scopeId" aria-describedby="access-scope-help" />
              </div>
            </div>
            <small id="access-scope-help">{t('Leave both scope fields empty for the entire panel.')}</small>
            <div><button className="flint-button" type="submit">{t('Assign role')}</button></div>
          </fieldset>
        </form>}
      </section>
    </div>
  )
}
