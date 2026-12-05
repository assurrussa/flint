<script setup lang="ts">
import { computed, nextTick, onScopeDispose, shallowRef, watch } from 'vue'

import {
  accessURL, assignmentChange, assignmentKey, createAccessEditor, memberChange,
  principalKey, principalLabel, roleChange, rolePermissionState, type AccessAssignment, type AccessData,
  type AccessPrincipal, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import RolePermissions from './RolePermissions.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { accessData: AccessData }>()
const { t } = useLocale()
let editor = createAccessEditor(props.accessData)
const state = shallowRef(editor.getState())
let unsubscribe = editor.subscribe(() => { state.value = editor.getState() })
onScopeDispose(() => unsubscribe())
const roleForm = shallowRef<AccessRole | 'new'>()
const editingRole = computed(() => roleForm.value && roleForm.value !== 'new' ? roleForm.value : undefined)
const createButton = shallowRef<HTMLButtonElement>()
const draftID = shallowRef('')
const draftName = shallowRef('')
const roleIDInput = shallowRef<HTMLInputElement>()
const roleNameInput = shallowRef<HTMLInputElement>()
const scopeMode = shallowRef('')
const scopeKind = shallowRef('')
async function openRole(role: AccessRole | 'new') {
  draftID.value = role === 'new' ? '' : role.id
  draftName.value = role === 'new' ? '' : role.name
  roleForm.value = role
  await nextTick()
  const input = role === 'new' ? roleIDInput.value : roleNameInput.value
  input?.focus()
}
async function closeRole() {
  roleForm.value = undefined
  await nextTick()
  createButton.value?.focus()
}
function resetForms() {
  roleForm.value = undefined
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

const members = computed(() => state.value.data.snapshot.members ?? [])
const roles = computed(() => state.value.data.snapshot.roles ?? [])
const assignments = computed(() => state.value.data.snapshot.assignments ?? [])
const knownKinds = computed(() => [...new Set(assignments.value.map(a => a.scope.kind).filter(Boolean))])
const knownIDs = computed(() => [...new Set(assignments.value.filter(a => a.scope.kind === scopeKind.value && a.scope.id).map(a => a.scope.id))])
const roleNames = computed(() => new Map(roles.value.map(role => [role.id, role.name])))
const permissionState = computed(() => rolePermissionState(editingRole.value, state.value.data))
const disabled = computed(() => state.value.busy || state.value.stale)
const refresh = () => void editor.refresh()

function removeMember(member: AccessPrincipal, event: MouseEvent) {
  void editor.remove({ operation: 'remove_member', principal: member }, {
    title: t('Remove membership for {name}?', { name: principalLabel(member) }),
    danger: true, confirmLabel: t('Remove membership'), trigger: event.currentTarget as HTMLElement,
  })
}

function removeRole(role: AccessRole, event: MouseEvent) {
  void editor.remove({ operation: 'delete_role', role }, {
    title: t('Delete “{name}”?', { name: role.name }),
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
    danger: true, confirmLabel: t('Revoke role'), trigger: event.currentTarget as HTMLElement,
  })
}

function onSubmit(event: Event, build: (form: FormData) => ReturnType<typeof assignmentChange>) {
  void editor.submit(build(new FormData(event.currentTarget as HTMLFormElement)))
}
</script>

<template>
  <Shell v-bind="props" :title="t('Access')" :active="accessURL">
    <header class="flint-heading">
      <h1>{{ t('Access') }}</h1>
      <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy" @click="refresh">
        {{ t('Refresh') }}
      </button>
    </header>
    <p v-if="state.message" :class="{ 'flint-alert': state.message.kind === 'error' }"
      :role="state.message.kind === 'error' ? 'alert' : 'status'">
      {{ t(state.message.text) }}
    </p>
    <p v-if="!state.data.writable">{{ t('The access provider is read-only.') }}</p>
    <div :key="state.version" class="flint-access">
      <section class="flint-panel flint-section" aria-labelledby="access-roles">
        <div class="flint-access-heading">
          <h2 id="access-roles">{{ t('Roles') }}</h2>
          <button v-if="state.data.writable" ref="createButton" class="flint-button" type="button" :disabled="disabled || !!roleForm"
            @click="openRole('new')">{{ t('Create role') }}</button>
        </div>
        <p class="flint-access-hint">{{ t('Define what someone can do. Assign the role to a member below to grant access.') }}</p>
        <p v-if="roles.length === 0">{{ t('No roles.') }}</p>
        <ul v-else>
          <li v-for="role in roles" :key="role.id">
            <div>
              {{ role.name }} <code>{{ role.id }}</code>
              <details v-if="role.permissions?.length" class="flint-role-permissions-summary">
                <summary>{{ t('Permissions: {count}', { count: role.permissions.length }) }}</summary>
                <small>{{ role.permissions.join(', ') }}</small>
              </details>
              <small v-else>{{ t('No permissions.') }}</small>
            </div>
            <div v-if="state.data.writable" class="flint-actions">
              <button class="flint-button flint-button-secondary" type="button"
                :disabled="disabled || editingRole?.id === role.id" @click="openRole(role)">{{ t('Edit') }}</button>
              <button class="flint-button flint-button-danger" type="button"
                :disabled="disabled" @click="removeRole(role, $event)">{{ t('Delete') }}</button>
            </div>
          </li>
        </ul>
        <form v-if="state.data.writable && roleForm" class="flint-role-form" :key="editingRole?.id ?? ''" @submit.prevent="onSubmit($event, form => roleChange(form, editingRole))">
          <fieldset :disabled="disabled">
            <legend>{{ t(editingRole ? 'Edit role' : 'Create role') }}</legend>
            <div class="flint-access-fields">
              <div class="flint-field">
                <label for="access-role-id">{{ t('Role ID') }}</label>
                <input id="access-role-id" ref="roleIDInput" v-model="draftID" name="roleId" :readonly="!!editingRole" required />
              </div>
              <div class="flint-field">
                <label for="access-role-name">{{ t('Role name') }}</label>
                <input id="access-role-name" ref="roleNameInput" v-model="draftName" name="roleName" required />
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
      </section>
      <section class="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{{ t('Members') }}</h2>
        <p class="flint-access-hint">{{ t('Add an existing account using its identity source and user ID.') }}</p>
        <p v-if="members.length === 0">{{ t('No members.') }}</p>
        <ul v-else>
          <li v-for="member in members" :key="principalKey(member)">
            <span>{{ principalLabel(member) }}</span>
            <button v-if="state.data.writable" class="flint-button flint-button-danger" type="button"
              :disabled="disabled" @click="removeMember(member, $event)">{{ t('Remove membership') }}</button>
          </li>
        </ul>
        <form v-if="state.data.writable" @submit.prevent="onSubmit($event, memberChange)">
          <fieldset :disabled="disabled">
            <div class="flint-access-fields">
              <div class="flint-field">
                <label for="access-namespace">{{ t('Member namespace') }}</label>
                <input id="access-namespace" name="namespace" required />
              </div>
              <div class="flint-field">
                <label for="access-subject">{{ t('Member subject') }}</label>
                <input id="access-subject" name="subject" required />
              </div>
            </div>
            <div><button class="flint-button" type="submit">{{ t('Add member') }}</button></div>
          </fieldset>
        </form>
      </section>
      <section class="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{{ t('Assigned roles') }}</h2>
        <p class="flint-access-hint">{{ t('Choose who gets the role and where it applies.') }}</p>
        <p v-if="assignments.length === 0">{{ t('No role assignments.') }}</p>
        <ul v-else>
          <li v-for="assignment in assignments" :key="assignmentKey(assignment)">
            <span>
              {{ principalLabel(assignment.principal) }}
              <small>{{ roleNames.get(assignment.roleId) ?? assignment.roleId }} · {{ scopeLabel(assignment) }}</small>
            </span>
            <button v-if="state.data.writable" class="flint-button flint-button-danger" type="button"
              :disabled="disabled" @click="revokeRole(assignment, $event)">{{ t('Revoke role') }}</button>
          </li>
        </ul>
        <form v-if="state.data.writable && members.length !== 0 && roles.length !== 0"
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
                <label for="access-scope-mode">{{ t('Scope') }}</label>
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
  </Shell>
</template>
