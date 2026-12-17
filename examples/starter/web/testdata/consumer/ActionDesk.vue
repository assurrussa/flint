<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { Button, Checkbox, PageHeader, Panel, RecordActionButton, Select, panelRequest, type ActionDescriptor } from '@assurrussa/flint-vue'
import { deskLabels, deskLink, remainingSelection, type DeskData } from './pages/actionDesk'
import './pages/actionDesk.css'

type Desk = DeskData<ActionDescriptor>

const props = defineProps<{ title: string, data: Desk, locale?: string, tickets: boolean }>()
const desk = shallowRef(props.data)
const selected = ref<string[]>([])
const all = ref<HTMLTableCellElement>()
const fallback = () => all.value?.querySelector('input') ?? null
const filter = ref(props.data.filter)
const sort = ref(props.data.descending ? 'desc' : 'asc')
const labels = computed(() => deskLabels(props.tickets, props.locale))
const selectAll = computed({
  get: () => !!desk.value.rows.length && selected.value.length === desk.value.rows.length,
  set: (value: boolean) => { selected.value = value ? desk.value.rows.map(row => row.id) : [] },
})
let active: AbortController | undefined
onScopeDispose(() => active?.abort())

async function refreshPage(reason: string) {
  active?.abort()
  const request = new AbortController()
  active = request
  const result = await panelRequest<Desk>(desk.value.refreshUrl, { signal: request.signal })
  if (!result.response.ok || !Array.isArray(result.data?.rows) || request.signal.aborted) throw new Error()
  desk.value = result.data
  selected.value = remainingSelection(reason, selected.value, result.data.rows)
  return result.data.action
}
</script>

<template>
  <div class="action-desk">
    <PageHeader :title="title" />
    <Panel :padded="false">
      <div class="desk-toolbar">
        <form :action="desk.url">
          <label>{{ labels.filter }}
            <Select v-model="filter" name="filter">
              <option value="">{{ labels.all }}</option>
              <option v-for="item in labels.items" :key="item.key" :value="item.key">{{ item.text }}</option>
            </Select>
          </label>
          <label>{{ labels.sort }}
            <Select v-model="sort" name="sort">
              <option value="asc">{{ labels.oldest }}</option>
              <option value="desc">{{ labels.newest }}</option>
            </Select>
          </label>
          <Button type="submit" variant="secondary">{{ labels.apply }}</Button>
        </form>
        <RecordActionButton :action="desk.action" :selected-ids="selected" :on-refresh="refreshPage" :focus-fallback="fallback" />
      </div>
      <div class="desk-scroll">
        <table :aria-label="title">
          <thead><tr>
            <th ref="all"><Checkbox v-model="selectAll" :aria-label="labels.selectAll" /></th>
            <th>{{ labels.item }}</th><th>{{ labels.filter }}</th><th>{{ labels.action }}</th>
          </tr></thead>
          <tbody>
            <tr v-if="!desk.rows.length"><td colspan="4">{{ labels.empty }}</td></tr>
            <tr v-for="row in desk.rows" :key="row.id" :data-selected="selected.includes(row.id)">
              <td><Checkbox :model-value="selected.includes(row.id)" :aria-label="labels.select + ' #' + row.id"
                @update:model-value="selected = $event ? [...selected, row.id] : selected.filter(id => id !== row.id)" /></td>
              <th scope="row"><span>#{{ row.id }}</span> {{ labels.description(row) }}</th>
              <td>{{ labels.state(row) }}</td>
              <td><RecordActionButton :action="desk.action" :record-id="row.id" :on-refresh="refreshPage" :focus-fallback="fallback" /></td>
            </tr>
          </tbody>
        </table>
      </div>
      <footer>
        <a v-if="desk.page > 1" :href="deskLink(desk, desk.page - 1)">{{ labels.previous }}</a>
        <span>{{ labels.page }} {{ desk.page }}</span>
        <a v-if="desk.hasNext" :href="deskLink(desk, desk.page + 1)">{{ labels.next }}</a>
      </footer>
    </Panel>
  </div>
</template>
