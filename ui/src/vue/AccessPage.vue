<script setup lang="ts">
import { computed, nextTick, onMounted, onScopeDispose, shallowRef, watch } from 'vue'

import {
  accessURL, assignmentChange, assignmentKey, assignmentsByMember, createAccessEditor, memberChange,
  matchingRoles, principalKey, principalLabel, roleAssignments, roleChange, rolePermissionState, type AccessAssignment, type AccessData,
  type AccessPrincipal, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import { permissionGroups } from '../shared/accessPermissions.ts'
import { accessSelection, accessTabs, assignmentURL, nextAccessTab, rememberAccessTab, type AccessTab } from '../shared/accessTabs.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { keyboardModifiesClick } from '../shared/navigation.ts'
import Badge from './Badge.vue'
import { useDraftGuard } from './composables.ts'
import Icon from './Icon.vue'
import Input from './Input.vue'
import { useLocale } from './locale.ts'
import RolePermissions from './RolePermissions.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { accessData: AccessData }>()
const { t } = useLocale()
const selection = shallowRef(accessSelection())
const active = computed(() => selection.value.tab)
const syncTab = () => { selection.value = accessSelection() }
onMounted(() => window.addEventListener('hashchange', syncTab))
onScopeDispose(() => {
  if (typeof window !== 'undefined') window.removeEventListener('hashchange', syncTab)
})
function select(tab: AccessTab) {
  selection.value = rememberAccessTab(tab)
}
function follow(event: MouseEvent, id?: string) {
  if (keyboardModifiesClick(event)) return
  event.preventDefault()
  selection.value = rememberAccessTab('assignments', id)
  document.getElementById('access-tab-assignments')?.focus()
}
function tabKey(tab: AccessTab, event: KeyboardEvent) {
  const target = nextAccessTab(tab, event.key)
  if (!target) return
  event.preventDefault()
  select(target)
  document.getElementById('access-tab-' + target)?.focus()
}
let editor = createAccessEditor(props.accessData)
const state = shallowRef(editor.getState())
useDraftGuard(() => state.value.drafts.length > 0)
let unsubscribe = editor.subscribe(() => { state.value = editor.getState() })
onScopeDispose(() => unsubscribe())
const roleForm = shallowRef<AccessRole | 'new'>()
const editingRole = computed(() => roleForm.value && roleForm.value !== 'new' ? roleForm.value : undefined)
const draftID = shallowRef('')
const draftName = shallowRef('')
const roleTrigger = shallowRef<HTMLElement>()
const roleSearch = shallowRef('')
const scopeMode = shallowRef('')
const scopeKind = shallowRef('')
async function openRole(role: AccessRole | 'new', event: MouseEvent) {
  const trigger = event.currentTarget as HTMLElement
  if (!await editor.startRole(trigger)) return
  roleTrigger.value = trigger
  draftID.value = role === 'new' ? '' : role.id
  draftName.value = role === 'new' ? '' : role.name
  roleForm.value = role
  await nextTick()
  document.getElementById(role === 'new' ? 'access-role-id' : 'access-role-name')?.focus()
}
async function closeRole() {
  editor.markDraft('roles', false)
  roleForm.value = undefined
  await nextTick()
  roleTrigger.value?.focus()
}
function resetForms() {
  roleForm.value = undefined
  roleSearch.value = ''
  scopeMode.value = ''
  scopeKind.value = ''
}
watch(() => props.accessData, initial => {
  unsubscribe()
  editor = createAccessEditor(initial)
  state.value = editor.getState()
  unsubscribe = editor.subscribe(() => { state.value = editor.getState() })
  resetForms()
})
watch(() => state.value.version, resetForms)

const owners = computed(() => new Set((state.value.data.snapshot.superusers ?? []).map(principalKey)))
const members = computed(() => state.value.data.snapshot.members ?? [])
const roles = computed(() => state.value.data.snapshot.roles ?? [])
const matches = computed(() => matchingRoles(roles.value, roleSearch.value))
const assignments = computed(() => state.value.data.snapshot.assignments ?? [])
const filtered = computed(() => roleAssignments(state.value.data.snapshot, selection.value.role))
const path = computed(() => state.value.data.url || accessURL)
const knownKinds = computed(() => [...new Set(assignments.value.map(a => a.scope.kind).filter(Boolean))])
const knownIDs = computed(() => [...new Set(assignments.value.filter(a => a.scope.kind === scopeKind.value && a.scope.id).map(a => a.scope.id))])
const memberAssignments = computed(() => assignmentsByMember(assignments.value))
const roleNames = computed(() => new Map(roles.value.map(role => [role.id, role.name])))
const permissionState = computed(() => rolePermissionState(editingRole.value, state.value.data))
const disabled = computed(() => state.value.busy || state.value.stale)
const refresh = (event: MouseEvent) => void editor.refresh(event.currentTarget as HTMLElement)

function roleInput(event: Event) {
  if ((event.target as HTMLInputElement).type !== 'search') editor.markDraft('roles')
}

function removeMember(member: AccessPrincipal, event: MouseEvent) {
  void editor.remove({ operation: 'remove_member', principal: member }, {
    title: t('Remove membership for {name}?', { name: principalLabel(member) }),
    message: t('This removes panel access and all role assignments for this member. The account is not deleted.'),
    danger: true, confirmLabel: t('Remove membership'), trigger: event.currentTarget as HTMLElement,
  })
}

function removeRole(role: AccessRole, event: MouseEvent) {
  void editor.remove({ operation: 'delete_role', role }, {
    title: t('Delete “{name}”?', { name: role.name }),
    message: t('This deletes the role and removes all its assignments.'),
    danger: true, confirmLabel: t('Delete'), trigger: event.currentTarget as HTMLElement,
  })
}

function scopeLabel(assignment: AccessAssignment) {
  const { kind, id } = assignment.scope
  return kind ? kind + '/' + id : t('Entire panel')
}

function revokeRole(assignment: AccessAssignment, event: MouseEvent) {
  void editor.remove({ operation: 'revoke_role', assignment }, {
    title: t('Revoke {role} from {name} in {scope}?', {
      role: roleNames.value.get(assignment.roleId) ?? assignment.roleId,
      name: principalLabel(assignment.principal), scope: scopeLabel(assignment),
    }),
    message: t('This removes only this role assignment in the selected scope. Other assignments and the account are unchanged.'),
    danger: true, confirmLabel: t('Revoke role'), trigger: event.currentTarget as HTMLElement,
  })
}

function onSubmit(event: Event, build: (form: FormData) => ReturnType<typeof assignmentChange>) {
  void editor.submit(build(new FormData(event.currentTarget as HTMLFormElement)))
}
</script>

<template>
  <Shell v-bind="props" :title="t('Access')" :active="accessData.url || accessURL">
    <header class="flint-heading">
      <h1>{{ t('Access') }}</h1>
      <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy" @click="refresh">
        <Icon name="refresh" />{{ t('Refresh') }}
      </button>
    </header>
    <p v-if="state.message" :class="{ 'flint-alert': state.message.kind === 'error' }"
      :role="state.message.kind === 'error' ? 'alert' : 'status'">
      {{ t(state.message.text) }}
    </p>
    <p v-if="!state.data.writable">{{ t('The access provider is read-only.') }}</p>
    <div class="flint-access">
      <div class="flint-access-tabs" role="tablist" :aria-label="t('Access sections')">
        <button v-for="tab in accessTabs" :id="'access-tab-' + tab.id" :key="tab.id" role="tab" type="button"
          :aria-selected="active === tab.id" :aria-controls="'access-panel-' + tab.id"
          :tabindex="active === tab.id ? 0 : -1" @click="select(tab.id)" @keydown="tabKey(tab.id, $event)">
          {{ t(tab.label) }}
        </button>
      </div>
      <div :key="state.version">
      <div role="tabpanel" id="access-panel-roles" aria-labelledby="access-tab-roles" tabindex="0" :hidden="active !== 'roles'">
      <section class="flint-panel flint-section" aria-labelledby="access-roles">
        <div class="flint-access-heading">
          <h2 id="access-roles">{{ t('Roles') }}</h2>
          <button v-if="state.data.writable" class="flint-button" type="button" :disabled="disabled || !!roleForm"
            @click="openRole('new', $event)"><Icon name="plus" />{{ t('Create role') }}</button>
        </div>
        <p class="flint-access-hint">{{ t('Define what someone can do. Assign the role to a member under Assignments to grant access.') }}</p>
        <Input v-if="roles.length > 5" v-model="roleSearch" type="search" :aria-label="t('Search roles')"
               :placeholder="t('Search roles')" :disabled="!!roleForm" />
        <p v-if="matches.length === 0">{{ t(roles.length ? 'No matching roles.' : 'No roles.') }}</p>
        <ul v-if="matches.length || roleForm === 'new'">
          <li v-for="role in roleForm === 'new' ? [null, ...matches] : matches" :key="role?.id ?? ''"
              class="flint-access-role" :role="role ? undefined : 'presentation'">
            <template v-if="role">
              <div class="flint-role-info">
                <div class="flint-role-title"><strong>{{ role.name }}</strong> <code>{{ role.id }}</code></div>
                <details v-if="role.permissions?.length" class="flint-role-permissions-summary">
                  <summary>{{ t('Permissions: {count}', { count: role.permissions.length }) }}</summary>
                  <div v-for="group in permissionGroups(role.permissions, t)" :key="group.key" class="flint-role-group">
                    <strong>{{ group.label }}</strong>
                    <span v-for="choice in group.choices" :key="choice.key">{{ choice.label }} <code>{{ choice.key }}</code></span>
                  </div>
                </details>
                <small v-else>{{ t('No permissions.') }}</small>
              </div>
              <a :href="assignmentURL(path, role.id)" class="flint-role-assignments"
                :aria-label="t('Assignments for {role}: {count}', { role: role.name, count: filtered.counts.get(role.id) ?? 0 })"
                @click="follow($event, role.id)">
                {{ t('Assignments') }} <Badge>{{ filtered.counts.get(role.id) ?? 0 }}</Badge>
              </a>
              <div v-if="state.data.writable" class="flint-actions">
                <button class="flint-button flint-button-secondary" type="button"
                  :disabled="disabled || editingRole?.id === role.id" @click="openRole(role, $event)"><Icon name="pencil" />{{ t('Edit') }}</button>
                <button class="flint-button flint-button-danger" type="button"
                  :disabled="disabled" @click="removeRole(role, $event)"><Icon name="trash" />{{ t('Delete') }}</button>
              </div>
            </template>
            <form v-if="state.data.writable && roleForm && editingRole?.id === role?.id" class="flint-role-form" :key="editingRole?.id ?? ''"
              @input="roleInput" @change="roleInput" @submit.prevent="onSubmit($event, form => roleChange(form, editingRole))">
              <fieldset :disabled="disabled">
                <legend>{{ t(editingRole ? 'Edit role' : 'Create role') }}</legend>
                <div class="flint-access-fields">
                  <div class="flint-field">
                    <label for="access-role-id">{{ t('Role ID') }}</label>
                    <input id="access-role-id" v-model="draftID" name="roleId" :readonly="!!editingRole" required />
                  </div>
                  <div class="flint-field">
                    <label for="access-role-name">{{ t('Role name') }}</label>
                    <input id="access-role-name" v-model="draftName" name="roleName" required />
                  </div>
                </div>
                <RolePermissions :permissions="state.data.permissions ?? []" :saved="editingRole?.permissions ?? []" />
                <small v-if="permissionState.preserved.length > 0">
                  {{ t('Preserved permissions') }}: {{ permissionState.preserved.join(', ') }}
                  <input v-for="permission in permissionState.preserved" :key="permission" type="hidden"
                    name="permission" :value="permission" />
                </small>
                <fieldset v-if="permissionState.dormant.length > 0" class="flint-permissions">
                  <legend>{{ t('Inactive permissions') }}</legend>
                  <p class="flint-access-hint">{{ t('These permissions do not grant access while their features are disabled. Select only those you want to remove.') }}</p>
                  <div class="flint-permission-choices">
                    <label v-for="permission in permissionState.dormant" :key="permission">
                      <input type="checkbox" name="removeDormantPermission" :value="permission" />
                      <span>{{ t('Remove from role') }}<code>{{ permission }}</code></span>
                    </label>
                  </div>
                </fieldset>
                <div class="flint-actions">
                  <button class="flint-button" type="submit">{{ t('Save') }}</button>
                  <button class="flint-button flint-button-secondary" type="button" @click="closeRole">{{ t('Cancel') }}</button>
                </div>
              </fieldset>
            </form>
          </li>
        </ul>
      </section>
      </div>
      <div role="tabpanel" id="access-panel-members" aria-labelledby="access-tab-members" tabindex="0" :hidden="active !== 'members'">
      <section class="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{{ t('Members') }}</h2>
        <p class="flint-access-hint">{{ t('Add an existing account using its identity source and user ID.') }}</p>
        <p v-if="members.length === 0">{{ t('No members.') }}</p>
        <ul v-else>
          <li v-for="member in members" :key="principalKey(member)">
            <div>
              <span>{{ principalLabel(member) }} <span v-if="owners.has(principalKey(member))" class="flint-access-owner">{{ t('Owner') }}</span></span>
              <small v-for="assignment in memberAssignments.get(principalKey(member)) ?? []" :key="assignmentKey(assignment)">
                {{ roleNames.get(assignment.roleId) ?? assignment.roleId }} · {{ scopeLabel(assignment) }}
              </small>
              <small v-if="!memberAssignments.has(principalKey(member))">{{ t('No role assignments.') }}</small>
            </div>
            <button v-if="state.data.writable" class="flint-button flint-button-danger" type="button"
              :disabled="disabled" @click="removeMember(member, $event)">{{ t('Remove membership') }}</button>
          </li>
        </ul>
        <form v-if="state.data.writable" @input="editor.markDraft('members')" @submit.prevent="onSubmit($event, memberChange)">
          <fieldset :disabled="disabled">
            <div class="flint-access-fields">
              <div class="flint-field">
                <div class="flint-access-label"><label for="access-namespace">{{ t('Member namespace') }}</label>
                  <details class="flint-access-help">
                    <summary :aria-label="t('Help: {name}', { name: t('Member namespace') })"
                      :title="t('Help: {name}', { name: t('Member namespace') })"><span aria-hidden="true">?</span></summary>
                    <p>{{ t('Use the account’s identity source, such as flint-admin for a local Flint account.') }}</p>
                  </details>
                </div>
                <input id="access-namespace" name="namespace" required />
              </div>
              <div class="flint-field">
                <div class="flint-access-label"><label for="access-subject">{{ t('Member subject') }}</label>
                  <details class="flint-access-help">
                    <summary :aria-label="t('Help: {name}', { name: t('Member subject') })"
                      :title="t('Help: {name}', { name: t('Member subject') })"><span aria-hidden="true">?</span></summary>
                    <p>{{ t('Enter the existing account’s ID in that identity source, not its name. For example: 1.') }}</p>
                  </details>
                </div>
                <input id="access-subject" name="subject" required />
              </div>
            </div>
            <div><button class="flint-button" type="submit">{{ t('Add member') }}</button></div>
          </fieldset>
        </form>
      </section>
      </div>
      <div role="tabpanel" id="access-panel-assignments" aria-labelledby="access-tab-assignments" tabindex="0" :hidden="active !== 'assignments'">
      <section class="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{{ t('Assigned roles') }}</h2>
        <p class="flint-access-hint">{{ t('Choose who gets the role and where it applies.') }}</p>
        <div v-if="selection.role !== undefined" class="flint-assignment-filter">
          <Badge tone="info">{{ filtered.role?.name ?? t('This role is unavailable.') }}</Badge>
          <a :href="assignmentURL(path)" @click="follow($event)">{{ t('Show all assignments') }}</a>
        </div>
        <p v-if="!filtered.visible.length">{{ t('No role assignments.') }}</p>
        <ul v-else>
          <li v-for="assignment in filtered.visible" :key="assignmentKey(assignment)">
            <span>
              {{ principalLabel(assignment.principal) }}
              <small>{{ roleNames.get(assignment.roleId) ?? assignment.roleId }} · {{ scopeLabel(assignment) }}</small>
            </span>
            <button v-if="state.data.writable" class="flint-button flint-button-danger" type="button"
              :disabled="disabled" @click="revokeRole(assignment, $event)">{{ t('Revoke role') }}</button>
          </li>
        </ul>
        <form v-if="state.data.writable && members.length !== 0 && roles.length !== 0"
          @input="editor.markDraft('assignments')" @change="editor.markDraft('assignments')"
          @submit.prevent="onSubmit($event, form => assignmentChange(form, members))">
          <fieldset :disabled="disabled">
            <div class="flint-access-fields">
              <div class="flint-field">
                <label for="access-assignment-member">{{ t('Member') }}</label>
                <select id="access-assignment-member" name="principal" required>
                  <option value="" disabled selected>—</option>
                  <option v-for="member in members" :key="principalKey(member)" :value="principalKey(member)">
                    {{ principalLabel(member) }}
                  </option>
                </select>
              </div>
              <div class="flint-field">
                <label for="access-assignment-role">{{ t('Role') }}</label>
                <select id="access-assignment-role" name="role" required>
                  <option value="" disabled selected>—</option>
                  <option v-for="role in roles" :key="role.id" :value="role.id">{{ role.name }} ({{ role.id }})</option>
                </select>
              </div>
              <div class="flint-field">
                <div class="flint-access-label"><label for="access-scope-mode">{{ t('Scope') }}</label>
                  <details class="flint-access-help">
                    <summary :aria-label="t('Help: {name}', { name: t('Scope') })"
                      :title="t('Help: {name}', { name: t('Scope') })"><span aria-hidden="true">?</span></summary>
                    <p>{{ t('Entire panel applies everywhere. One application scope applies only to a type and ID your app recognises, for example team / 42.') }}</p>
                  </details>
                </div>
                <select id="access-scope-mode" v-model="scopeMode" name="scopeMode" required>
                  <option value="" disabled>{{ t('Choose a scope') }}</option>
                  <option value="limited">{{ t('One application scope') }}</option>
                  <option value="panel">{{ t('Entire panel') }}</option>
                </select>
              </div>
            </div>
            <div v-if="scopeMode === 'limited'" class="flint-access-scope">
              <small id="access-scope-help">{{ t('Use a kind and ID defined by your application. Suggestions come from existing assignments.') }}</small>
              <div class="flint-access-fields">
                <div class="flint-field">
                  <label for="access-scope-kind">{{ t('Scope kind') }}</label>
                  <input id="access-scope-kind" v-model="scopeKind" name="scopeKind" aria-describedby="access-scope-help" required pattern=".*\S.*" :title="t('Enter a value other than spaces.')" list="access-known-kinds" />
                  <datalist id="access-known-kinds"><option v-for="kind in knownKinds" :key="kind" :value="kind" /></datalist>
                </div>
                <div class="flint-field">
                  <label for="access-scope-id">{{ t('Scope ID') }}</label>
                  <input :key="scopeKind" id="access-scope-id" name="scopeId" aria-describedby="access-scope-help" required pattern=".*\S.*" :title="t('Enter a value other than spaces.')" list="access-known-ids" />
                  <datalist id="access-known-ids"><option v-for="id in knownIDs" :key="id" :value="id" /></datalist>
                </div>
              </div>
            </div>
            <div><button class="flint-button" type="submit">{{ t('Assign role') }}</button></div>
          </fieldset>
        </form>
      </section>
      </div>
      </div>
    </div>
  </Shell>
</template>
