<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed } from 'vue'

import type { ListProps } from '../shared/contracts.ts'
import { display, filterValues, pageURL } from '../shared/list.ts'
import Shell from './Shell.vue'

const props = defineProps<ListProps>()
const columns = computed(() => props.resource.fields.filter(field => field.read))
const filterFields = computed(() => props.resource.fields.filter(field => field.filter))

function filter(event: Event) {
  if (event.currentTarget instanceof HTMLFormElement) {
    router.get(props.resource.url, filterValues(event.currentTarget))
  }
}
</script>

<template>
  <Shell :appearance="appearance" :navigation="navigation" :home-url="homeUrl" :title="resource.title" :active="resource.url">
    <header class="flint-heading">
      <h1>{{ resource.title }}</h1>
      <Link v-if="resource.canCreate" class="flint-button" :href="resource.url + '/create'">New record</Link>
    </header>
    <section class="flint-panel" :aria-label="resource.title">
      <form v-if="filterFields.length" :key="JSON.stringify(filters)" class="flint-filters"
            @submit.prevent="filter">
        <div v-for="field in filterFields" :key="field.key" class="flint-field">
          <label :for="'filter-' + field.key">{{ field.label }}</label>
          <input :id="'filter-' + field.key" :name="'filter.' + field.key" :value="filters?.[field.key] ?? ''">
        </div>
        <button class="flint-button flint-button-secondary" type="submit">Filter</button>
        <Link v-if="Object.keys(filters ?? {}).length" :href="resource.url">Clear filters</Link>
      </form>
      <div class="flint-table-wrap">
        <table v-if="rows?.length" class="flint-table">
          <thead>
            <tr>
              <th v-for="field in columns" :key="field.key" scope="col">{{ field.label }}</th>
              <th scope="col">Actions</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id">
              <td v-for="field in columns" :key="field.key">{{ display(row.values[field.key]) }}</td>
              <td><Link v-if="row.editUrl" :href="row.editUrl">Edit</Link></td>
            </tr>
          </tbody>
        </table>
        <p v-else class="flint-empty">No records found.</p>
      </div>
      <div class="flint-pagination" aria-label="Pagination">
        <span class="flint-count">{{ total }} {{ total === 1 ? 'record' : 'records' }}</span>
        <Link v-if="page > 1" :href="pageURL(props, page - 1)">Previous</Link>
        <Link v-if="page * pageSize < total" :href="pageURL(props, page + 1)">Next</Link>
      </div>
    </section>
  </Shell>
</template>
