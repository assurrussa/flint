<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed } from 'vue'

import type { ListProps } from '../shared/contracts.ts'
import { display, filterValues, pageURL, resourceFilters } from '../shared/list.ts'
import { localized, recordCount } from '../shared/locale.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ListProps>()
const columns = computed(() => props.resource.fields.filter(field => field.read))
const filterFields = computed(() => resourceFilters(props.resource))
const { locale, t } = useLocale()
const title = computed(() => localized(locale.value.language, props.resource.title, props.resource.titles))

function filter(event: Event) {
  if (event.currentTarget instanceof HTMLFormElement) {
    router.get(props.resource.url, filterValues(event.currentTarget))
  }
}
</script>

<template>
  <Shell v-bind="props" :title="title" :active="resource.url">
    <header class="flint-heading">
      <h1>{{ title }}</h1>
      <Link v-if="resource.canCreate" class="flint-button" :href="resource.url + '/create'">
        <Icon name="plus" />{{ t('New record') }}
      </Link>
    </header>
    <section class="flint-panel" :aria-label="title">
      <form v-if="filterFields.length" :key="JSON.stringify(filters)" class="flint-filters" @submit.prevent="filter">
        <div v-for="field in filterFields" :key="field.key" class="flint-field">
          <label :for="'filter-' + field.key">{{ localized(locale.language, field.label, field.labels) }}</label>
          <input v-if="field.kind === 'toggle'" :id="'filter-' + field.key" :name="'filter.' + field.key" type="checkbox"
                 value="true" :checked="filters?.[field.key] === 'true'">
          <select v-else-if="field.kind === 'boolean'" :id="'filter-' + field.key" :name="'filter.' + field.key"
                  :value="filters?.[field.key] ?? ''">
            <option value="">{{ t('Any') }}</option><option value="true">{{ t('Yes') }}</option><option value="false">{{ t('No') }}</option>
          </select>
          <input v-else :id="'filter-' + field.key" :name="'filter.' + field.key" :value="filters?.[field.key] ?? ''"
                 :inputmode="field.kind === 'integer' ? 'numeric' : undefined">
        </div>
        <button class="flint-button flint-button-secondary" type="submit">{{ t('Filter') }}</button>
        <Link v-if="Object.keys(filters ?? {}).length" :href="resource.url">{{ t('Clear filters') }}</Link>
      </form>
      <div class="flint-table-wrap">
        <table v-if="rows?.length" class="flint-table">
          <thead>
            <tr>
              <th v-for="field in columns" :key="field.key" scope="col">{{ localized(locale.language, field.label, field.labels) }}</th>
              <th scope="col">{{ t('Actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id">
              <td v-for="field in columns" :key="field.key">{{ display(row.values[field.key], locale.language) }}</td>
              <td><Link v-if="row.editUrl" :href="row.editUrl">{{ t('Edit') }}</Link></td>
            </tr>
          </tbody>
        </table>
        <p v-else class="flint-empty">{{ t('No records found.') }}</p>
      </div>
      <div class="flint-pagination" :aria-label="t('Pagination')">
        <span class="flint-count">{{ recordCount(locale.language, total) }}</span>
        <Link v-if="page > 1" :href="pageURL(props, page - 1)">{{ t('Previous') }}</Link>
        <Link v-if="page * pageSize < total" :href="pageURL(props, page + 1)">{{ t('Next') }}</Link>
      </div>
    </section>
  </Shell>
</template>
