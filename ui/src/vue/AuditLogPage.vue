<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { ref } from 'vue'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import type { ShellProps } from '../shared/contracts.ts'
import { auditFilterError, auditFilters, auditGrid, auditQuery, auditSuggestions, type AuditLog } from '../shared/history.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'
import '../shared/list.css'
import '../shared/history.css'

const props = defineProps<ShellProps & { audit: AuditLog }>()
const { locale, t } = useLocale()
const error = ref('')
const input = ref<Record<string, string>>({ ...props.audit.filters })

function filter(event: Event) {
  const query = auditQuery(event.currentTarget as HTMLFormElement)
  error.value = auditFilterError(query)
  if (!error.value) router.get(props.audit.url, query)
}
</script>

<template>
  <Shell v-bind="props" :title="t('Audit log')">
    <header class="flint-heading"><h1>{{ t('Audit log') }}</h1></header>
    <section class="flint-panel flint-list flint-audit" :aria-label="t('Audit log')">
      <form class="flint-audit-filters" role="search" :aria-label="t('Filters')"
            @input="error = ''" @submit.prevent="filter">
        <div v-if="audit.databases" class="flint-field">
          <label for="audit-database">{{ t('Journal database') }}</label>
          <select id="audit-database" name="database" :value="audit.database">
            <option v-for="item in audit.databases" :key="item.key" :value="item.key">{{ item.label }}</option>
          </select>
        </div>
        <input v-else-if="audit.database" type="hidden" name="database" :value="audit.database" />
        <div v-for="[key, label] in auditFilters" :key="key" class="flint-field">
          <label :for="'audit-' + key">{{ t(label) }}</label>
          <input :id="'audit-' + key" :name="key" :type="key === 'from' || key === 'until' ? 'date' : 'text'"
                 :list="key === 'source' || key === 'outcome' ? 'audit-options-' + key : undefined"
                 :placeholder="key === 'actor' ? 'flint-admin/42' : undefined"
                 v-model="input[key]" />
        </div>
        <datalist v-for="key in ['source', 'outcome']" :key="key" :id="'audit-options-' + key">
          <option v-for="option in auditSuggestions(key, locale.language)" :key="option.value" v-bind="option" />
        </datalist>
        <div class="flint-actions">
          <button type="submit" class="flint-button">{{ t('Filter') }}</button>
          <Link class="flint-button flint-button-secondary" :href="audit.database ? audit.url + '?database=' + encodeURIComponent(audit.database) : audit.url">{{ t('Reset') }}</Link>
        </div>
        <p v-if="error" role="alert">{{ t(error) }}</p>
      </form>
      <DataGrid v-bind="auditGrid(audit, locale.language)" />
      <nav v-if="audit.next" class="flint-pagination" :aria-label="t('Pagination')">
        <Link :href="audit.next" class="flint-button flint-button-secondary">{{ t('Next') }}</Link>
      </nav>
    </section>
  </Shell>
</template>
