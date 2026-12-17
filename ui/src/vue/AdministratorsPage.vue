<script setup lang="ts">
import { computed, ref } from 'vue'
import { administratorRoleKey, matchingAdministrators, type LocalAdministrator } from '../shared/administrators.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import Shell from './Shell.vue'
import Input from './Input.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps & { administrators: LocalAdministrator[] }>()
const { t } = useLocale()
const search = ref('')
const matches = computed(() => matchingAdministrators(props.administrators, search.value))
</script>

<template>
  <Shell v-bind="props" :title="t('Administrators')">
    <header class="flint-heading"><h1>{{ t('Administrators') }}</h1></header>
    <div class="flint-access">
      <section class="flint-panel flint-section" :aria-label="t('Administrators')">
        <p class="flint-access-hint">{{ t('Local Flint accounts and their role assignments.') }}</p>
        <Input v-if="administrators.length" v-model="search" type="search"
               :aria-label="t('Search administrators')" :placeholder="t('Search administrators')" />
        <p v-if="!matches.length" role="status">{{ t(administrators.length ? 'No results for this search.' : 'No administrators.') }}</p>
        <ul v-else>
          <li v-for="account in matches" :key="account.id">
            <div>
              <strong>{{ account.displayName || account.email }}</strong>
              <span v-if="account.owner" class="flint-access-owner">{{ t('Owner') }}</span>
              <small v-if="account.displayName">{{ account.email }}</small>
              <small><code>flint-admin/{{ account.id }}</code> · {{ t(account.member ? 'RBAC member' : 'No RBAC membership') }}</small>
            </div>
            <div>
              <template v-if="account.roles?.length">
                <small v-for="role in account.roles" :key="administratorRoleKey(role)">
                  {{ role.name || role.id }} · {{ role.scope.kind ? role.scope.kind + '/' + role.scope.id : t('Entire panel') }}
                </small>
              </template>
              <small v-else>{{ t('No role assignments.') }}</small>
            </div>
          </li>
        </ul>
      </section>
    </div>
  </Shell>
</template>
