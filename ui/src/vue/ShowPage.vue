<script setup lang="ts">
import { type Component, computed, defineAsyncComponent, onScopeDispose, ref, shallowRef, watch } from 'vue'
import slots from 'virtual:flint-slots'
import { Link, router } from '@inertiajs/vue3'

import type { ListProps, ListRecord, Resource, ShellProps } from '../shared/contracts.ts'
import { createListActions, rowActionTrigger } from '../shared/list.ts'
import { localizedTitle } from '../shared/locale.ts'
import { pageShell } from '../shared/page.ts'
import { recordTitle } from '../shared/presentation.ts'
import { actionCatalog, recordActionControls, type ActionControl } from '../shared/recordActions.ts'
import {
  loadRecordAttachments, loadRecordFileSizes, recordAttachmentsURL,
  recordDetailProps, recordDetailSlot, showBreadcrumbs, type RecordAttachments,
} from '../shared/recordDetail.ts'
import { recordLanguagesView } from '../shared/recordLanguages.ts'
import ActionButtons from './ActionButtons.vue'
import Alert from './Alert.vue'
import DetailLayout from './DetailLayout.vue'
import Icon from './Icon.vue'
import ImagePreview from './ImagePreview.vue'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import RecordDetailFields from './RecordDetailFields.vue'
import RecordLanguage from './RecordLanguage.vue'
import RepeaterPreview from './RepeaterPreview.vue'
import Shell from './Shell.vue'
import ShellSlots from './ShellSlots.vue'
import '../shared/list.css'
import '../shared/presentation.css'

const ActionDialog = defineAsyncComponent(() => import('./ActionDialog.vue'))

export interface ShowPageProps extends ShellProps {
  resource: Resource
  record: ListRecord
  backUrl: string
  formQuery?: string
  detailAttachments?: boolean
  recordActions?: ListProps['recordActions']
}

const props = defineProps<ShowPageProps>()
const { locale, t } = useLocale()
const title = computed(() => localizedTitle(locale.value.language, props.resource))
const readableDetail = computed(() => props.resource.fields.filter(field => field.read && !field.hideOnDetail))
const selectedLanguage = ref('')
const content = computed(() => recordLanguagesView(props.resource.fields, selectedLanguage.value, locale.value.language))
const contentLocale = computed({
  get: () => content.value.current,
  set: value => { selectedLanguage.value = value },
})
const shownRecord = computed(() => content.value.detail(props.record) ?? props.record)
const heading = computed(() => recordTitle(props.resource, shownRecord.value) ?? `${title.value} #${props.record.id}`)
const formSuffix = computed(() => props.formQuery ? '?' + props.formQuery : '')
const detail = computed(() => slots[recordDetailSlot(props.resource.key)] as Component | undefined)

const listCtx = computed<ListProps>(() => ({
  ...props,
  rows: [props.record],
  page: 1,
  pageSize: 1,
  total: 1,
}))
const actions = createListActions(router, {
  onDeleted: location => router.visit(props.backUrl || location),
})
const state = shallowRef(actions.getState())
onScopeDispose(actions.subscribe(() => { state.value = actions.getState() }))
const blocked = computed(() => state.value.busy || state.value.needsRefresh)
const catalog = computed(() => actionCatalog(listCtx.value))

const fileSizes = shallowRef<{ row: ListRecord, sizes: Record<string, number> }>()
watch([() => props.record, detail], ([row, customDetail], _, onCleanup) => {
  if (customDetail || !row.fileInfo) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  void loadRecordFileSizes(row, request.signal, props.resource.fields).then(sizes => {
    if (!request.signal.aborted) fileSizes.value = { row, sizes }
  })
}, { immediate: true })

const attachments = shallowRef<RecordAttachments | null>(null)
const attachmentsLink = computed(() => !detail.value && props.detailAttachments
  ? recordAttachmentsURL(props.resource.url, props.record.id) : '')
watch([attachmentsLink, () => props.record], ([link], _, onCleanup) => {
  attachments.value = null
  if (!link) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  void loadRecordAttachments(link, request.signal).then(result => {
    if (!request.signal.aborted) attachments.value = result
  })
}, { immediate: true })
const gallery = computed(() => attachments.value?.link === attachmentsLink.value ? attachments.value : null)

const imagePreview = ref<InstanceType<typeof ImagePreview>>()
function previewImage(label: string, fullSize?: string) {
  return { label: t('Open image: {name}', { name: label }), open: (src: string, alt: string) => imagePreview.value?.show(fullSize || src, alt) }
}

function startAction(control: ActionControl, trigger?: HTMLElement) {
  void actions.beginAction(listCtx.value, control, trigger)
}

function refreshRecord() {
  router.reload({ preserveState: true, preserveScroll: true } as never)
}
</script>

<template>
  <Shell v-bind="pageShell(props)" :breadcrumbs="showBreadcrumbs(props.breadcrumbs, resource.url, backUrl, heading)"
         :title="heading" :active="resource.url">
    <PageHeader :title="heading" :hint="`${title} #${record.id}`" :back="{ url: backUrl, label: t('Back to list') }">
      <ActionButtons :controls="recordActionControls(catalog, record, locale.language)" :blocked="blocked" @start="startAction" />
      <Link v-if="record.editUrl" :href="record.editUrl + formSuffix" class="flint-button">
        <Icon name="pencil" />{{ t('Edit') }}
      </Link>
      <button v-if="record.restoreUrl" type="button" class="flint-button flint-button-secondary" :disabled="blocked"
              @click="actions.restore(listCtx, record)">
        <Icon name="refresh" />{{ t('Restore') }}
      </button>
      <button v-if="record.deleteUrl" type="button" class="flint-button flint-button-danger" :disabled="blocked"
              @click="actions.confirmRemove(listCtx, record, rowActionTrigger($event.currentTarget as HTMLElement))">
        <Icon name="trash" />{{ t(resource.softDelete ? 'Move to trash' : 'Delete') }}
      </button>
      <button v-if="record.forceDeleteUrl" type="button" class="flint-button flint-button-danger" :disabled="blocked"
              @click="actions.confirmForceDelete(listCtx, record, rowActionTrigger($event.currentTarget as HTMLElement))">
        <Icon name="trash" />{{ t('Delete permanently') }}
      </button>
    </PageHeader>
    <section class="flint-panel flint-record-detail flint-record-show" :aria-label="heading">
      <Alert v-if="state.message" :tone="state.error ? 'error' : 'info'">{{ t(state.message) }}</Alert>
      <RecordLanguage v-model="contentLocale" :locales="content.locales" />
      <component :is="detail" v-if="detail" :key="record.id" v-bind="recordDetailProps(shownRecord, readableDetail)" />
      <DetailLayout v-else :key="record.id" :layout="resource.presentation?.viewLayout" :relations-url="record.relationsUrl"
                    :fields="readableDetail" :history-url="record.historyUrl" :refresh-record="refreshRecord" v-slot="{ group }">
        <RecordDetailFields :resource="resource" :viewed="record" :shown-record="shownRecord" :fields="group.fields"
                            :columns="group.columns" :file-sizes="fileSizes?.row === record ? fileSizes.sizes : undefined"
                            :preview-image="previewImage" />
      </DetailLayout>
      <RepeaterPreview v-if="!detail && record.repeaterUrl"
                       :key="`repeaters-${record.id}:${record.revision}`" :url="record.repeaterUrl" />
      <section v-if="attachmentsLink" class="flint-record-attachments" :aria-label="t('Attachments')">
        <h3>{{ t('Attachments') }}</h3>
        <p v-if="!gallery" role="status">{{ t('Loading attachments…') }}</p>
        <p v-else-if="gallery.failed" role="status">{{ t('Could not load attachments.') }}</p>
        <p v-else-if="!gallery.items.length">{{ t('No media attachments.') }}</p>
        <ul v-else>
          <li v-for="item in gallery.items" :key="item.id">
            <video v-if="item.kind === 'video'" :src="item.url" controls playsinline preload="none" :aria-label="item.label" />
            <a v-else-if="item.kind === 'file'" :href="item.url" download>{{ item.label }}</a>
            <a v-else-if="item.openInNewTab === true" :href="item.url" target="_blank" rel="noopener"
              :aria-label="t('Open image: {name}', { name: item.label })">
              <img :src="item.url" :alt="item.label" loading="lazy" />
            </a>
            <button v-else type="button" aria-haspopup="dialog" :aria-label="t('Open image: {name}', { name: item.label })"
              @click="imagePreview?.show(item.url, item.label)">
              <img :src="item.url" :alt="item.label" loading="lazy" />
            </button>
            <span v-if="item.kind !== 'file'">{{ item.label }}</span>
          </li>
        </ul>
      </section>
      <ShellSlots :entries="props.slots?.['resource.detail']" :props="{ ...listCtx, resource, record }" />
    </section>
    <ActionDialog v-if="state.actionForm" :draft="state.actionForm" :busy="state.busy" @cancel="actions.cancelAction"
                  @change="actions.changeActionField" @submit="actions.submitAction(listCtx)" />
    <ImagePreview ref="imagePreview" />
  </Shell>
</template>
