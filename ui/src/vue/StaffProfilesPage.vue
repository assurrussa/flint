<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'

import { localized } from '../shared/locale.ts'
import { createStaffProfileEditor, type StaffProfilesPageProps } from '../shared/staffProfiles.ts'
import '../shared/staffProfiles.css'
import { focusFirstInvalid } from '../shared/writeState.ts'
import Alert from './Alert.vue'
import Badge from './Badge.vue'
import Button from './Button.vue'
import Drawer from './Drawer.vue'
import FormField from './FormField.vue'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import Panel from './Panel.vue'
import Shell from './Shell.vue'

const props = defineProps<StaffProfilesPageProps>()
const { locale, t } = useLocale()
const title = computed(() => localized(locale.value.language, props.title, props.titles))
const searchInput = ref(props.search ?? '')
const drawerForm = ref<HTMLFormElement | null>(null)

watch(() => props.search, next => { searchInput.value = next ?? '' })

let editor = createStaffProfileEditor(props.listUrl, {
  onSaved: () => router.reload({ only: ['staff'] }),
  onAccessChanged: () => router.reload({ only: ['staff'] }),
})
const state = shallowRef(editor.getState())
let unsub = editor.subscribe(() => { state.value = editor.getState() })

watch(() => props.listUrl, nextUrl => {
  unsub()
  editor.dispose()
  editor = createStaffProfileEditor(nextUrl, {
    onSaved: () => router.reload({ only: ['staff'] }),
    onAccessChanged: () => router.reload({ only: ['staff'] }),
  })
  state.value = editor.getState()
  unsub = editor.subscribe(() => { state.value = editor.getState() })
})

watch(() => state.value.write.validation, count => {
  if (count > 0) void nextTick(() => focusFirstInvalid(drawerForm.value))
})

onScopeDispose(() => {
  unsub()
  editor.dispose()
})

const fieldMap = computed(() => new Map(props.fields.map(f => [f.key, f])))
const readOnlyKeys = computed(() => {
  const editSet = new Set(state.value.editable)
  return state.value.readable.filter(key => !editSet.has(key))
})
const totalPages = computed(() => Math.max(1, Math.ceil((props.staff.total || 0) / Math.max(1, props.staff.pageSize || 25))))

function submitSearch() {
  const params = new URLSearchParams()
  if (searchInput.value.trim()) params.set('search', searchInput.value.trim())
  const target = params.size ? `${props.listUrl}?${params}` : props.listUrl
  router.get(target, {}, { preserveState: true })
}

function clearSearch() {
  searchInput.value = ''
  router.get(props.listUrl, {}, { preserveState: true })
}

function goToPage(page: number) {
  const params = new URLSearchParams()
  if (props.search) params.set('search', props.search)
  if (page > 1) params.set('page', String(page))
  const target = params.size ? `${props.listUrl}?${params}` : props.listUrl
  router.get(target, {}, { preserveState: true })
}
</script>

<template>
  <Shell v-bind="props" :title="title" :active="listUrl">
    <PageHeader :title="title">
      <template v-if="adminDirectoryUrl" #actions>
        <a class="flint-button flint-button-secondary" :href="adminDirectoryUrl" data-staff-admin-link="">
          {{ t('Administrators') }}
        </a>
      </template>
    </PageHeader>
    <Panel>
      <div class="flint-staff-toolbar">
        <form class="flint-staff-search" role="search" @submit.prevent="submitSearch">
          <input
            v-model="searchInput"
            type="search"
            name="search"
            :aria-label="t('Search staff')"
            :placeholder="t('Search staff')"
          >
          <Button variant="secondary" type="submit">{{ t('Search') }}</Button>
          <Button v-if="search" variant="secondary" @click="clearSearch">{{ t('Clear search') }}</Button>
        </form>
        <Badge tone="neutral">{{ t('Employees: {count}', { count: staff.total }) }}</Badge>
      </div>

      <div class="flint-table-wrap">
        <table class="flint-table" data-staff-table="">
          <thead>
            <tr>
              <th scope="col">{{ t('Employee') }}</th>
              <th v-for="field in fields" :key="field.key" scope="col">
                {{ localized(locale.language, field.label, field.labels) }}
              </th>
              <th scope="col">{{ t('Actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!staff.items.length">
              <td :colspan="fields.length + 2">{{ t('No staff members found.') }}</td>
            </tr>
            <tr v-for="item in staff.items" :key="item.id" :data-staff-row="item.id">
              <th scope="row">
                <span class="flint-staff-name">{{ item.name }}</span>
                <span v-if="item.subtitle" class="flint-staff-subtitle">{{ item.subtitle }}</span>
              </th>
              <td v-for="field in fields" :key="field.key">{{ item.values?.[field.key] || '—' }}</td>
              <td>
                <Button variant="secondary" :data-staff-open="item.id" @click="editor.openProfile(item.id)">
                  {{ item.editable ? t('Edit') : t('View') }}
                </Button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="totalPages > 1" class="flint-staff-footer">
        <Button variant="secondary" :disabled="staff.page <= 1" @click="goToPage(staff.page - 1)">
          {{ t('Previous') }}
        </Button>
        <span>{{ staff.page }} / {{ totalPages }}</span>
        <Button variant="secondary" :disabled="staff.page >= totalPages" @click="goToPage(staff.page + 1)">
          {{ t('Next') }}
        </Button>
      </div>
    </Panel>

    <Drawer
      :open="state.open"
      :title="state.record?.name ?? t('Employee profile')"
      size="md"
      @close="editor.close()"
    >
      <p v-if="state.loading">{{ t('Loading…') }}</p>
      <Alert v-if="state.loadError" tone="error">{{ t(state.loadError) }}</Alert>
      <Alert v-if="state.write.phase === 'unknown'" tone="danger">
        {{ t('The result could not be confirmed. Check the record before retrying.') }}
        <template #actions>
          <Button variant="secondary" @click="editor.reloadAfterUnknown()">
            {{ t('Reload current profile') }}
          </Button>
        </template>
      </Alert>
      <Alert v-if="state.write.phase === 'error' && state.write.message" tone="error">
        {{ t(state.write.message) }}
      </Alert>
      <Alert v-if="state.write.conflict" tone="warning" :title="t('This staff profile changed since you opened it.')">
        <p>{{ t('Review the latest values before saving again.') }}</p>
        <template #actions>
          <Button variant="primary" data-staff-conflict-keep="" @click="editor.resolveConflict(true)">
            {{ t('Apply draft to current revision') }}
          </Button>
          <Button variant="secondary" data-staff-conflict-reload="" @click="editor.resolveConflict(false)">
            {{ t('Reload current profile') }}
          </Button>
        </template>
      </Alert>
      <form v-if="state.record" ref="drawerForm" class="flint-staff-form" data-staff-form="" @submit.prevent="editor.save()">
        <p v-if="state.record.subtitle" class="flint-staff-subtitle">{{ state.record.subtitle }}</p>
        <dl v-if="readOnlyKeys.length" class="flint-staff-readonly-list">
          <div v-for="key in readOnlyKeys" :key="key">
            <dt v-if="fieldMap.get(key)">{{ localized(locale.language, fieldMap.get(key)!.label, fieldMap.get(key)!.labels) }}</dt>
            <dd>{{ state.record.values[key] || '—' }}</dd>
          </div>
        </dl>
        <template v-for="key in state.editable" :key="key">
          <FormField
            v-if="fieldMap.get(key)"
            :id="'staff-field-' + key"
            :label="localized(locale.language, fieldMap.get(key)!.label, fieldMap.get(key)!.labels)"
            :required="fieldMap.get(key)!.required"
            :error="state.write.errors[key]"
          >
            <input
              :id="'staff-field-' + key"
              type="text"
              :disabled="state.write.busy || state.write.phase === 'unknown'"
              :aria-invalid="state.write.errors[key] ? 'true' : undefined"
              :value="state.draft[key] ?? ''"
              @input="editor.setField(key, ($event.target as HTMLInputElement).value)"
            >
          </FormField>
        </template>
      </form>
      <template v-if="state.record && state.saveUrl" #actions>
        <Button variant="secondary" :disabled="state.write.busy" @click="editor.close()">
          {{ t('Cancel') }}
        </Button>
        <Button
          variant="primary"
          :loading="state.write.phase === 'saving'"
          :disabled="!state.hasChanges || state.write.busy || state.write.phase === 'unknown' || !!state.write.conflict"
          data-staff-save=""
          @click="editor.save()"
        >
          {{ t('Save profile') }}
        </Button>
      </template>
    </Drawer>
  </Shell>
</template>
