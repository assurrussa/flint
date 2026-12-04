<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'

import {
  accessURL, assignmentChange, assignmentKey, createAccessEditor, memberChange,
  principalKey, principalLabel, roleChange, rolePermissionState, type AccessAssignment, type AccessData,
  type AccessPrincipal, type AccessRole,
} from '../shared/access.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { accessData: AccessData }>()
const { t } = useLocale()
let editor = createAccessEditor(props.accessData)
const state = shallowRef(editor.getState())
let unsubscribe = editor.subscribe(() => { state.value = editor.getState() })
onScopeDispose(() => unsubscribe())
const editingRole = shallowRef<AccessRole>()
watch(() => props.accessData, initial => {
  unsubscribe()
  editor = createAccessEditor(initial)
  state.value = editor.getState()
  unsubscribe = editor.subscribe(() => { state.value = editor.getState() })
  editingRole.value = undefined
})
watch(() => state.value.version, () => { editingRole.value = undefined })

const members = computed(() => state.value.data.snapshot.members ?? [])
const roles = computed(() => state.value.data.snapshot.roles ?? [])
const assignments = computed(() => state.value.data.snapshot.assignments ?? [])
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

function onSubmit(event: Event, build: typeof memberChange | typeof roleChange
  | ((form: FormData) => ReturnType<typeof assignmentChange>)) {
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
      <section class="flint-panel flint-section" aria-labelledby="access-members">
        <h2 id="access-members">{{ t('Members') }}</h2>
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
      <section class="flint-panel flint-section" aria-labelledby="access-roles">
        <h2 id="access-roles">{{ t('Roles') }}</h2>
        <p v-if="roles.length === 0">{{ t('No roles.') }}</p>
        <ul v-else>
          <li v-for="role in roles" :key="role.id">
            <span>
              {{ role.name }} <code>{{ role.id }}</code>
              <small>{{ role.permissions?.length ? role.permissions.join(', ') : t('No permissions.') }}</small>
            </span>
            <div v-if="state.data.writable" class="flint-actions">
              <button class="flint-button flint-button-secondary" type="button"
                :disabled="disabled" @click="editingRole = role">{{ t('Edit') }}</button>
              <button class="flint-button flint-button-danger" type="button"
                :disabled="disabled" @click="removeRole(role, $event)">{{ t('Delete') }}</button>
            </div>
          </li>
        </ul>
        <form v-if="state.data.writable" :key="editingRole?.id ?? ''" @submit.prevent="onSubmit($event, roleChange)">
          <fieldset :disabled="disabled">
            <legend>{{ t(editingRole ? 'Edit role' : 'Create role') }}</legend>
            <div class="flint-access-fields">
              <div class="flint-field">
                <label for="access-role-id">{{ t('Role ID') }}</label>
                <input id="access-role-id" name="roleId" :value="editingRole?.id ?? ''" :readonly="!!editingRole" required />
              </div>
              <div class="flint-field">
                <label for="access-role-name">{{ t('Role name') }}</label>
                <input id="access-role-name" name="roleName" :value="editingRole?.name ?? ''" required />
              </div>
            </div>
            <fieldset class="flint-access-permissions">
              <legend>{{ t('Permissions') }}</legend>
              <label v-for="permission in state.data.permissions ?? []" :key="permission">
                <input name="permission" type="checkbox" :value="permission"
                  :checked="editingRole?.permissions?.includes(permission)" /> {{ permission }}
              </label>
            </fieldset>
            <small v-if="permissionState.preserved.length > 0">
              {{ t('Preserved permissions') }}: {{ permissionState.preserved.join(', ') }}
              <input v-for="permission in permissionState.preserved" :key="permission" type="hidden"
                name="permission" :value="permission" />
            </small>
            <small v-if="permissionState.retired.length > 0">
              {{ t('Saving removes these retired permissions') }}: {{ permissionState.retired.join(', ') }}
            </small>
            <div class="flint-actions">
              <button class="flint-button" type="submit">{{ t('Save') }}</button>
              <button v-if="editingRole" class="flint-button flint-button-secondary" type="button"
                @click="editingRole = undefined">{{ t('Cancel') }}</button>
            </div>
          </fieldset>
        </form>
      </section>
      <section class="flint-panel flint-section" aria-labelledby="access-assignments">
        <h2 id="access-assignments">{{ t('Assigned roles') }}</h2>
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
                <label for="access-scope-kind">{{ t('Scope kind') }}</label>
                <input id="access-scope-kind" name="scopeKind" aria-describedby="access-scope-help" />
              </div>
              <div class="flint-field">
                <label for="access-scope-id">{{ t('Scope ID') }}</label>
                <input id="access-scope-id" name="scopeId" aria-describedby="access-scope-help" />
              </div>
            </div>
            <small id="access-scope-help">{{ t('Leave both scope fields empty for the entire panel.') }}</small>
            <div><button class="flint-button" type="submit">{{ t('Assign role') }}</button></div>
          </fieldset>
        </form>
      </section>
    </div>
  </Shell>
</template>
