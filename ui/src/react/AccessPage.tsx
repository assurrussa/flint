import { useEffect, useRef, useState, useSyncExternalStore } from 'react'

import {
  accessURL, assignmentChange, assignmentKey, assignmentsByMember, createAccessEditor, memberChange,
  matchingRoles, principalKey, principalLabel, roleAssignments, roleChange, rolePermissionState, type AccessData, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import { permissionGroups } from '../shared/accessPermissions.ts'
import { accessSelection, accessTabs, assignmentURL, nextAccessTab, rememberAccessTab, type AccessTab } from '../shared/accessTabs.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { keyboardModifiesClick } from '../shared/navigation.ts'
import { useDraftGuard } from './hooks.ts'
import { Input } from './Controls.tsx'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { Badge } from './primitives.tsx'
import { RolePermissions } from './RolePermissions.tsx'
import { Shell } from './Shell.tsx'

export function AccessPage(props: ShellProps & { accessData: AccessData }) {
  const { t } = useLocale()
  return (
    <Shell {...props} title={t('Access')} active={props.accessData.url || accessURL}>
      <AccessEditor key={(props.accessData.url || accessURL) + ':' + props.accessData.snapshot.generation} initial={props.accessData} />
    </Shell>
  )
}

function AccessEditor({ initial }: { initial: AccessData }) {
  const { t } = useLocale()
  const [editor] = useState(() => createAccessEditor(initial))
  const [{ tab: active, role }, setSelection] = useState(() => accessSelection())
  const select = (tab: AccessTab) => setSelection(rememberAccessTab(tab))
  function follow(event: MouseEvent, id?: string) {
    if (keyboardModifiesClick(event)) return
    event.preventDefault()
    setSelection(rememberAccessTab('assignments', id))
    document.getElementById('access-tab-assignments')?.focus()
  }
  useEffect(() => {
    const sync = () => setSelection(accessSelection())
    window.addEventListener('hashchange', sync)
    return () => window.removeEventListener('hashchange', sync)
  }, [])
  const { data, drafts, busy, stale, message, version } = useSyncExternalStore(editor.subscribe, editor.getState)
  useDraftGuard(drafts.length > 0)
  return (
    <>
      <header className="flint-heading">
        <h1>{t('Access')}</h1>
        <button className="flint-button flint-button-secondary" type="button" disabled={busy}
          onClick={event => void editor.refresh(event.currentTarget)}><Icon name="refresh" />{t('Refresh')}</button>
      </header>
      {message && <p className={message.kind === 'error' ? 'flint-alert' : undefined}
        role={message.kind === 'error' ? 'alert' : 'status'}>{t(message.text)}</p>}
      {!data.writable && <p>{t('The access provider is read-only.')}</p>}
      <div className="flint-access">
        <div className="flint-access-tabs" role="tablist" aria-label={t('Access sections')}>
          {accessTabs.map(tab => <button key={tab.id} id={'access-tab-' + tab.id}
            type="button" role="tab" aria-controls={'access-panel-' + tab.id} aria-selected={tab.id === active}
            tabIndex={tab.id === active ? 0 : -1} onClick={() => select(tab.id)}
            onKeyDown={event => {
              const target = nextAccessTab(tab.id, event.key)
              if (!target) return
              event.preventDefault()
              select(target)
              document.getElementById('access-tab-' + target)?.focus()
            }}>{t(tab.label)}</button>)}
        </div>
        <AccessLists key={version} data={data} disabled={busy || stale} editor={editor} active={active} filter={role} follow={follow} />
      </div>
    </>
  )
}

function AccessHelp({ label, message }: { label: string; message: string }) {
  return <details className="flint-access-help">
    <summary aria-label={label} title={label}><span aria-hidden="true">?</span></summary>
    <p>{message}</p>
  </details>
}

type ListsProps = {
  active: AccessTab
  data: AccessData
  disabled: boolean
  editor: ReturnType<typeof createAccessEditor>
  filter?: string
  follow: (event: MouseEvent, id?: string) => void
}

function AccessLists({ active, data, disabled, editor, filter, follow }: ListsProps) {
  const { t } = useLocale()
  const [roleForm, setRoleForm] = useState<AccessRole | 'new'>()
  const editingRole = roleForm && roleForm !== 'new' ? roleForm : undefined
  const roleTrigger = useRef<HTMLButtonElement>(null)
  const [scopeMode, setScopeMode] = useState('')
  const [scopeKind, setScopeKind] = useState('')
  const { writable, snapshot } = data
  const permissions = data.permissions ?? []
  const { preserved: preservedPermissions, dormant: dormantPermissions } = rolePermissionState(editingRole, data)
  const members = snapshot.members ?? []
  const owners = new Set((snapshot.superusers ?? []).map(principalKey))
  const roles = snapshot.roles ?? []
  const [roleSearch, setRoleSearch] = useState('')
  const matches = matchingRoles(roles, roleSearch)
  const assignments = snapshot.assignments ?? []
  const { counts, role: filtered, visible } = roleAssignments(snapshot, filter)
  const path = data.url || accessURL
  const roleNames = new Map(roles.map(role => [role.id, role.name]))
  const memberAssignments = assignmentsByMember(assignments)
  const roleEditor = writable && roleForm && <form className="flint-role-form" key={editingRole?.id ?? ''}
    onChange={event => {
      const target = event.nativeEvent.target
      if (target instanceof HTMLInputElement && target.type !== 'search') editor.markDraft('roles')
    }} onSubmit={event => {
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
          onClick={() => { editor.markDraft('roles', false); setRoleForm(undefined); requestAnimationFrame(() => roleTrigger.current?.focus()) }}>{t('Cancel')}</button>
      </div>
    </fieldset>
  </form>
  return (
    <>
      <div role="tabpanel" id="access-panel-roles" aria-labelledby="access-tab-roles" tabIndex={0} hidden={active !== 'roles'}>
      <section className="flint-panel flint-section" aria-labelledby="access-roles">
        <div className="flint-access-heading">
          <h2 id="access-roles">{t('Roles')}</h2>
          {writable && <button className="flint-button" type="button" disabled={disabled || !!roleForm}
            onClick={event => { roleTrigger.current = event.currentTarget; setRoleForm('new') }}><Icon name="plus" />{t('Create role')}</button>}
        </div>
        <p className="flint-access-hint">{t('Define what someone can do. Assign the role to a member under Assignments to grant access.')}</p>
        {roles.length > 5 && <Input type="search" aria-label={t('Search roles')} placeholder={t('Search roles')}
          disabled={!!roleForm} value={roleSearch} onChange={event => setRoleSearch(event.currentTarget.value)} />}
        {roleForm === 'new' && roleEditor}
        {matches.length === 0 ? <p>{t(roles.length ? 'No matching roles.' : 'No roles.')}</p> : <ul>
          {matches.map(role => (
            <li key={role.id} className="flint-access-role">
              <div className="flint-role-info">
                <div className="flint-role-title"><strong>{role.name}</strong> <code>{role.id}</code></div>
                {role.permissions?.length ? <details className="flint-role-permissions-summary">
                  <summary>{t('Permissions: {count}', { count: role.permissions.length })}</summary>
                  {permissionGroups(role.permissions, t).map(group => (
                    <div key={group.key} className="flint-role-group">
                      <strong>{group.label}</strong>
                      {group.choices.map(choice => <span key={choice.key}>{choice.label} <code>{choice.key}</code></span>)}
                    </div>
                  ))}
                </details> : <small>{t('No permissions.')}</small>}
              </div>
              <a href={assignmentURL(path, role.id)} className="flint-role-assignments"
                aria-label={t('Assignments for {role}: {count}', { role: role.name, count: counts.get(role.id) ?? 0 })}
                onClick={event => follow(event.nativeEvent, role.id)}>
                {t('Assignments')} <Badge>{counts.get(role.id) ?? 0}</Badge>
              </a>
              {writable && <div className="flint-actions">
                <button className="flint-button flint-button-secondary" type="button" disabled={disabled || editingRole?.id === role.id}
                  onClick={async event => {
                    const trigger = event.currentTarget
                    if (await editor.startRole(trigger)) {
                      roleTrigger.current = trigger
                      setRoleForm(role)
                    }
                  }}><Icon name="pencil" />{t('Edit')}</button>
                <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                  onClick={event => void editor.remove({ operation: 'delete_role', role }, {
                    title: t('Delete “{name}”?', { name: role.name }),
                    message: t('This deletes the role and removes all its assignments.'), danger: true,
                    confirmLabel: t('Delete'), trigger: event.currentTarget,
                  })}><Icon name="trash" />{t('Delete')}</button>
              </div>}
              {editingRole?.id === role.id && roleEditor}
            </li>
          ))}
        </ul>}
      </section>
      </div>
      <div role="tabpanel" id="access-panel-members" aria-labelledby="access-tab-members" tabIndex={0} hidden={active !== 'members'}>
      <section className="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{t('Members')}</h2>
        <p className="flint-access-hint">{t('Add an existing account using its identity source and user ID.')}</p>
        {members.length === 0 ? <p>{t('No members.')}</p> : <ul>
          {members.map(member => (
            <li key={principalKey(member)}>
              <div>
                <span>{principalLabel(member)} {owners.has(principalKey(member)) && <span className="flint-access-owner">{t('Owner')}</span>}</span>
                {(memberAssignments.get(principalKey(member)) ?? []).map(assignment =>
                  <small key={assignmentKey(assignment)}>{roleNames.get(assignment.roleId) ?? assignment.roleId}
                    {' · '}{assignment.scope.kind ? assignment.scope.kind + '/' + assignment.scope.id : t('Entire panel')}</small>
                )}
                {!memberAssignments.has(principalKey(member)) && <small>{t('No role assignments.')}</small>}
              </div>
              {writable && <button className="flint-button flint-button-danger" type="button" disabled={disabled}
                onClick={event => void editor.remove({ operation: 'remove_member', principal: member }, {
                  title: t('Remove membership for {name}?', { name: principalLabel(member) }),
                  message: t('This removes panel access and all role assignments for this member. The account is not deleted.'),
                  danger: true, confirmLabel: t('Remove membership'), trigger: event.currentTarget,
                })}>{t('Remove membership')}</button>}
            </li>
          ))}
        </ul>}
        {writable && <form onChange={() => editor.markDraft('members')} onSubmit={event => {
          event.preventDefault()
          void editor.submit(memberChange(new FormData(event.currentTarget)))
        }}>
          <fieldset disabled={disabled}>
            <div className="flint-access-fields">
              <div className="flint-field">
                <div className="flint-access-label"><label htmlFor="access-namespace">{t('Member namespace')}</label>
                  <AccessHelp label={t('Help: {name}', { name: t('Member namespace') })} message={t('Use the account’s identity source, such as flint-admin for a local Flint account.')} />
                </div>
                <input id="access-namespace" name="namespace" required />
              </div>
              <div className="flint-field">
                <div className="flint-access-label"><label htmlFor="access-subject">{t('Member subject')}</label>
                  <AccessHelp label={t('Help: {name}', { name: t('Member subject') })} message={t('Enter the existing account’s ID in that identity source, not its name. For example: 1.')} />
                </div>
                <input id="access-subject" name="subject" required />
              </div>
            </div>
            <div><button className="flint-button" type="submit">{t('Add member')}</button></div>
          </fieldset>
        </form>}
      </section>
      </div>
      <div role="tabpanel" id="access-panel-assignments" aria-labelledby="access-tab-assignments" tabIndex={0} hidden={active !== 'assignments'}>
      <section className="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{t('Assigned roles')}</h2>
        <p className="flint-access-hint">{t('Choose who gets the role and where it applies.')}</p>
        {filter !== undefined && <div className="flint-assignment-filter">
          <Badge tone="info">{filtered?.name ?? t('This role is unavailable.')}</Badge>
          <a href={assignmentURL(path)} onClick={event => follow(event.nativeEvent)}>{t('Show all assignments')}</a>
        </div>}
        {visible.length === 0 ? <p>{t('No role assignments.')}</p> : <ul>
          {visible.map(assignment => {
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
                    message: t('This removes only this role assignment in the selected scope. Other assignments and the account are unchanged.'),
                    danger: true, confirmLabel: t('Revoke role'), trigger: event.currentTarget,
                  })}>{t('Revoke role')}</button>}
              </li>
            )
          })}
        </ul>}
        {writable && members.length !== 0 && roles.length !== 0 && <form onChange={() => editor.markDraft('assignments')} onSubmit={event => {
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
                <div className="flint-access-label"><label htmlFor="access-scope-mode">{t('Scope')}</label>
                  <AccessHelp label={t('Help: {name}', { name: t('Scope') })} message={t('Entire panel applies everywhere. One application scope applies only to a type and ID your app recognises, for example team / 42.')} />
                </div>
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
    </>
  )
}
