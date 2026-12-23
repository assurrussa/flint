<script setup lang="ts">
import { computed, type Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import GridImage from '../datagrid/vue/GridImage.vue'
import type { Field, FieldChoice, FieldValue, ListRecord } from '../shared/contracts.ts'
import { recordFieldHref, recordFilePreviewURL, recordFileSize, recordMediaSource } from '../shared/recordDetail.ts'
import InlineEdit from './InlineEdit.vue'
import { useLocale } from './locale.ts'
import RecordValue from './RecordValue.vue'

const props = defineProps<{
  row: ListRecord
  field: Field
  label: string
  value: FieldValue | undefined
  secondary: boolean
  blocked: boolean
  choices?: FieldChoice[]
  trackEditor: () => () => void
  previewImage: (label: string, fullSize?: string) => { label: string; open: (src: string, alt: string) => void }
}>()

const { locale, t } = useLocale()
const displayRenderers = registeredFields as Record<string, Component | undefined>
const custom = computed(() => {
  const key = props.field.indexComponent ?? props.field.displayComponent
  return key ? displayRenderers[key] : undefined
})
const file = computed(() => props.row.fileInfo?.[props.field.key])
const source = computed(() => file.value ? recordMediaSource(props.value) : '')
const primary = computed(() => recordFilePreviewURL(source.value, 'primary'))
const link = computed(() => recordFieldHref(props.row.fieldLinks?.[props.field.key], props.field.externalLink))
</script>

<template>
  <template v-if="custom">
    <a v-if="link" :href="link" :referrerpolicy="field.externalLink ? 'no-referrer' : undefined">
      <component :is="custom" :field="field" :value="value ?? null" :record="row.values" mode="index" />
    </a>
    <component :is="custom" v-else-if="secondary" :field="field" :value="value ?? null" :record="row.values" mode="index" />
    <InlineEdit v-else :track-editor="trackEditor" :row="row" :field="field" :blocked="blocked" :choices="choices">
      <component :is="custom" :field="field" :value="value ?? null" :record="row.values" mode="index" />
    </InlineEdit>
  </template>
  <GridImage v-else-if="field.display" :value="typeof value === 'string' ? value : null" :display="field.display" :alt="label" :preview="previewImage(label)" />
  <div v-else-if="file && source" class="flint-list-file-preview">
    <GridImage v-if="file.preview === 'image'" :value="recordFilePreviewURL(source)" display="image" :alt="label" :preview="previewImage(label, primary)" />
    <div>
      <div class="flint-list-file-links">
        <a v-if="file.preview" :href="primary" target="_blank" rel="noopener">{{ t('Open file') }}</a>
        <a :href="source" download>{{ t('Download') }}</a>
      </div>
      <small v-if="file.mime || file.size !== undefined" class="flint-file-meta">{{
        [file.mime, file.size === undefined ? '' : recordFileSize(file.size, locale.language)].filter(Boolean).join(' · ')
      }}</small>
    </div>
  </div>
  <a v-else-if="typeof value === 'string' && value && field.upload" :href="value" download>{{ t('Download') }}</a>
  <a v-else-if="link" :href="link" :referrerpolicy="field.externalLink ? 'no-referrer' : undefined">
    <RecordValue :field="field" :value="value" />
  </a>
  <RecordValue v-else-if="secondary" :field="field" :value="value" />
  <InlineEdit v-else :track-editor="trackEditor" :row="row" :field="field" :blocked="blocked" :choices="choices">
    <RecordValue boolean-icon :field="field" :value="value" />
  </InlineEdit>
</template>
