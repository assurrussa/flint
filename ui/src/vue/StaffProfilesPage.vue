<script setup lang="ts">
import TableScroll from './TableScroll.vue'
import { router } from '@inertiajs/vue3'
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'

import { localized } from '../shared/locale.ts'
import { formatProfileValue } from '../shared/profileForm.ts'
import { createStaffProfileEditor, requestStaffClose, type StaffProfilesPageProps } from '../shared/staffProfiles.ts'
import '../shared/staffProfiles.css'
import { focusFirstInvalid } from '../shared/writeState.ts'
import Alert from './Alert.vue'
import Badge from './Badge.vue'
import Button from './Button.vue'
import { useDraftGuard } from './composables.ts'
import Drawer from './Drawer.vue'
import Input from './Input.vue'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import Panel from './Panel.vue'
import ProfileForm from './ProfileForm.vue'
import Shell from './Shell.vue'

const props = defineProps<StaffProfilesPageProps>()
const { locale, t } = useLocale()
const title = computed(() => localized(locale.value.language, props.title, props.titles))
const searchInput = ref(props.search ?? '')
const drawerBody = ref<HTMLDivElement | null>(null)

watch(() => props.search, next => { searchInput.value = next ?? '' })

let editor = createStaffProfileEditor(props.listUrl, {
  fields: props.fields,
  onSaved: () => router.reload({ only: ['staff'] }),
  onAccessChanged: () => router.reload({ only: ['staff'] }),
})
const state = shallowRef(editor.getState())
useDraftGuard(() => state.value.open && (state.value.hasChanges || state.value.write.busy))
const close = () => { void requestStaffClose(editor) }
let unsub = editor.subscribe(() => { state.value = editor.getState() })

watch([() => props.listUrl, () => props.fields], ([nextUrl, nextFields]) => {
  unsub()
  editor.dispose()
  editor = createStaffProfileEditor(nextUrl, {
    fields: nextFields,
    onSaved: () => router.reload({ only: ['staff'] }),
    onAccessChanged: () => router.reload({ only: ['staff'] }),
  })
  state.value = editor.getState()
  unsub = editor.subscribe(() => { state.value = editor.getState() })
})

watch(() => state.value.write.validation, count => {
  if (count > 0) void nextTick(() => focusFirstInvalid(drawerBody.value))
})

onScopeDispose(() => {
  unsub()
  editor.dispose()
})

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
          <Input
            v-model="searchInput"
            type="search"
            name="search"
            :aria-label="t('Search staff')"
            :placeholder="t('Search staff')"
          />
          <Button variant="secondary" type="submit">{{ t('Search') }}</Button>
          <Button v-if="search" variant="secondary" @click="clearSearch">{{ t('Clear search') }}</Button>
        </form>
        <Badge tone="neutral">{{ t('Employees: {count}', { count: staff.total }) }}</Badge>
      </div>

      <TableScroll>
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
              <td v-for="field in fields" :key="field.key">
                {{ formatProfileValue(field, item.values?.[field.key], locale.language) }}
              </td>
              <td>
                <Button variant="secondary" :data-staff-open="item.id" @click="editor.openProfile(item.id)">
                  {{ item.editable ? t('Edit') : t('View') }}
                </Button>
              </td>
            </tr>
          </tbody>
        </table>
      </TableScroll>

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
      @close="close"
    >
      <div ref="drawerBody">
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
        <template v-if="state.record">
          <p v-if="state.record.subtitle" class="flint-staff-subtitle">{{ state.record.subtitle }}</p>
          <ProfileForm
            :fields="fields"
            :sections="sections"
            :values="state.draft"
            :errors="state.write.errors"
            :read-only-keys="readOnlyKeys"
            :editable-keys="state.editable"
            :read-only-values="state.record.values"
            :disabled="state.write.busy || state.write.phase === 'unknown'"
            id-prefix="staff-field-"
            data-staff-form=""
            @change="(key, val) => editor.setField(key, val)"
            @submit="editor.save()"
          />
        </template>
      </div>
      <template v-if="state.record && state.saveUrl" #actions>
        <Button variant="secondary" :disabled="state.write.busy" @click="close">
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
