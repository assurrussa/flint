<script setup lang="ts">
import { administratorRoleKey, type LocalAdministrator } from '../shared/administrators.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import Shell from './Shell.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps & { administrators: LocalAdministrator[] }>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Administrators')">
    <header class="flint-heading"><h1>{{ t('Administrators') }}</h1></header>
    <div class="flint-access">
      <section class="flint-panel flint-section" :aria-label="t('Administrators')">
        <p class="flint-access-hint">{{ t('Local Flint accounts and their role assignments.') }}</p>
        <p v-if="!administrators.length">{{ t('No administrators.') }}</p>
        <ul v-else>
          <li v-for="account in administrators" :key="account.id">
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
