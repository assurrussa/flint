import { useRef, useState, useSyncExternalStore } from 'react'

import {
  accessURL, assignmentChange, assignmentKey, createAccessEditor, memberChange,
  principalKey, principalLabel, roleChange, rolePermissionState, type AccessData, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import { RolePermissions } from './RolePermissions.tsx'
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
  const [roleForm, setRoleForm] = useState<AccessRole | 'new'>()
  const editingRole = roleForm && roleForm !== 'new' ? roleForm : undefined
  const createButton = useRef<HTMLButtonElement>(null)
  const [scopeMode, setScopeMode] = useState('')
  const [scopeKind, setScopeKind] = useState('')
  const { writable, snapshot } = data
  const permissions = data.permissions ?? []
  const { preserved: preservedPermissions, dormant: dormantPermissions } = rolePermissionState(editingRole, data)
  const members = snapshot.members ?? []
  const roles = snapshot.roles ?? []
  const assignments = snapshot.assignments ?? []
  const roleNames = new Map(roles.map(role => [role.id, role.name]))
  return (
    <div className="flint-access">
      <section className="flint-panel flint-section" aria-labelledby="access-roles">
        <div className="flint-access-heading">
          <h2 id="access-roles">{t('Roles')}</h2>
          {writable && <button ref={createButton} className="flint-button" type="button" disabled={disabled || !!roleForm}
            onClick={() => setRoleForm('new')}>{t('Create role')}</button>}
        </div>
        <p className="flint-access-hint">{t('Define what someone can do. Assign the role to a member below to grant access.')}</p>
        {roles.length === 0 ? <p>{t('No roles.')}</p> : <ul>
          {roles.map(role => (
            <li key={role.id}>
              <div>
                {role.name} <code>{role.id}</code>
                {role.permissions?.length ? <details className="flint-role-permissions-summary">
                  <summary>{t('Permissions: {count}', { count: role.permissions.length })}</summary>
                  <small>{role.permissions.join(', ')}</small>
                </details> : <small>{t('No permissions.')}</small>}
              </div>
              {writable && <div className="flint-actions">
                <button className="flint-button flint-button-secondary" type="button" disabled={disabled || editingRole?.id === role.id}
                  onClick={() => setRoleForm(role)}>{t('Edit')}</button>
                <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                  onClick={event => void editor.remove({ operation: 'delete_role', role }, {
                    title: t('Delete “{name}”?', { name: role.name }), danger: true,
                    confirmLabel: t('Delete'), trigger: event.currentTarget,
                  })}>{t('Delete')}</button>
              </div>}
            </li>
          ))}
        </ul>}
        {writable && roleForm && <form className="flint-role-form" key={editingRole?.id ?? ''} onSubmit={event => {
          event.preventDefault()
          void editor.submit(roleChange(new FormData(event.currentTarget), editingRole))
        }}>
          <fieldset disabled={disabled}>
            <legend>{t(editingRole ? 'Edit role' : 'Create role')}</legend>
            <div className="flint-access-fields">
              <div className="flint-field">
                <label htmlFor="access-role-id">{t('Role ID')}</label>
                <input id="access-role-id" name="roleId" defaultValue={editingRole?.id} readOnly={!!editingRole} autoFocus={!editingRole} required />
              </div>
              <div className="flint-field">
                <label htmlFor="access-role-name">{t('Role name')}</label>
                <input id="access-role-name" name="roleName" defaultValue={editingRole?.name} autoFocus={!!editingRole} required />
              </div>
            </div>
            <RolePermissions permissions={permissions} saved={editingRole?.permissions ?? []} />
            {preservedPermissions.length > 0 && <small>
              {t('Preserved permissions')}: {preservedPermissions.join(', ')}
              {preservedPermissions.map(permission => <input key={permission} type="hidden" name="permission" value={permission} />)}
            </small>}
            {dormantPermissions.length > 0 && <fieldset className="flint-permissions">
              <legend>{t('Inactive permissions')}</legend>
              <p className="flint-access-hint">{t('These permissions do not grant access while their features are disabled. Select only those you want to remove.')}</p>
              <div className="flint-permission-choices">
                {dormantPermissions.map(permission => <label key={permission}>
                  <input type="checkbox" name="removeDormantPermission" value={permission} />
                  <span>{t('Remove from role')}<code>{permission}</code></span>
                </label>)}
              </div>
            </fieldset>}
            <div className="flint-actions">
              <button className="flint-button" type="submit">{t('Save')}</button>
              <button className="flint-button flint-button-secondary" type="button"
                onClick={() => { setRoleForm(undefined); requestAnimationFrame(() => createButton.current?.focus()) }}>{t('Cancel')}</button>
            </div>
          </fieldset>
        </form>}
      </section>
      <section className="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{t('Members')}</h2>
        <p className="flint-access-hint">{t('Add an existing account using its identity source and user ID.')}</p>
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
      <section className="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{t('Assigned roles')}</h2>
        <p className="flint-access-hint">{t('Choose who gets the role and where it applies.')}</p>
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
                <label htmlFor="access-scope-mode">{t('Scope')}</label>
                <select id="access-scope-mode" name="scopeMode" required value={scopeMode}
                  onChange={e => setScopeMode(e.currentTarget.value)}>
                  <option value="" disabled>{t('Choose a scope')}</option>
                  <option value="limited">{t('One application scope')}</option>
                  <option value="panel">{t('Entire panel')}</option>
                </select>
              </div>
            </div>
            {scopeMode === 'limited' && <div className="flint-access-scope">
              <small id="access-scope-help">{t('Use a kind and ID defined by your application. Suggestions come from existing assignments.')}</small>
              <div className="flint-access-fields">
                <div className="flint-field">
                  <label htmlFor="access-scope-kind">{t('Scope kind')}</label>
                  <input id="access-scope-kind" name="scopeKind" aria-describedby="access-scope-help" required pattern=".*\S.*" title={t('Enter a value other than spaces.')}
                    list="access-known-kinds" value={scopeKind} onChange={e => setScopeKind(e.currentTarget.value)} />
                  <datalist id="access-known-kinds">{Array.from(new Set(assignments.map(a => a.scope.kind).filter(Boolean)),
                    kind => <option key={kind} value={kind} />)}</datalist>
                </div>
                <div className="flint-field">
                  <label htmlFor="access-scope-id">{t('Scope ID')}</label>
                  <input key={scopeKind} id="access-scope-id" name="scopeId" aria-describedby="access-scope-help" required pattern=".*\S.*" title={t('Enter a value other than spaces.')} list="access-known-ids" />
                  <datalist id="access-known-ids">{Array.from(new Set(assignments.filter(a => a.scope.kind === scopeKind && a.scope.id).map(a => a.scope.id)),
                    id => <option key={id} value={id} />)}</datalist>
                </div>
              </div>
            </div>}
            <div><button className="flint-button" type="submit">{t('Assign role')}</button></div>
          </fieldset>
        </form>}
      </section>
    </div>
  )
}
