<script setup lang="ts">
import { computed, type Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import GridImage from '../datagrid/vue/GridImage.vue'
import type { Field, ListRecord, Resource } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { recordFieldHref, recordFilePreviewURL, recordFileSize, recordMediaSource } from '../shared/recordDetail.ts'
import { parseRichTextBlocks } from '../shared/richTextFormatting.ts'
import { useLocale } from './locale.ts'
import RecordValue from './RecordValue.vue'
import Tooltip from './Tooltip.vue'

const props = defineProps<{
  resource: Resource
  viewed: ListRecord
  shownRecord: ListRecord
  fields: Field[]
  columns?: number
  fileSizes?: Record<string, number>
  previewImage: (label: string, fullSize?: string) => { label: string; open: (src: string, alt: string) => void }
}>()

const { locale, t } = useLocale()
const displayRenderers = registeredFields as Record<string, Component | undefined>

const items = computed(() => props.fields.map(field => {
  const row = props.viewed
  const value = props.shownRecord.values[field.key]
  const media = row.fileInfo?.[field.key]
  const source = field.upload ? recordMediaSource(value) : ''
  return {
    field,
    value,
    custom: field.displayComponent ? displayRenderers[field.displayComponent] : undefined,
    label: localized(locale.value.language, field.label, field.labels),
    source,
    previewSource: media?.preview ? recordFilePreviewURL(source) : source,
    preview: media?.preview ?? field.upload?.preview,
    mime: media?.mime,
    size: media?.size ?? props.fileSizes?.[field.key],
    primaryURL: media?.preview ? recordFilePreviewURL(source, 'primary') : '',
    tooltip: row.fieldTooltips?.[field.key] || (field.tooltip && t(field.tooltip)),
    link: recordFieldHref(row.fieldLinks?.[field.key], field.externalLink),
    richTextBlocks: field.kind === 'richtext' && row.richTextDocs?.[field.key]
      ? parseRichTextBlocks(row.richTextDocs[field.key])
      : null,
  }
}))
</script>

<template>
  <dl :data-columns="columns">
    <div v-for="item in items" :key="item.field.key" :data-field-key="item.field.key"
         :data-featured="resource.presentation?.previewField === item.field.key && !!item.source || undefined">
      <dt>{{ item.label }}<Tooltip v-if="item.tooltip" v-slot="{ id }" :text="item.tooltip"><span class="flint-field-tip" tabindex="0" :aria-describedby="id">ⓘ</span></Tooltip></dt>
      <dd>
        <component :is="item.custom" v-if="item.custom" :field="item.field" :value="item.value ?? null" :record="shownRecord.values" mode="detail" />
        <GridImage v-else-if="item.field.display" :value="typeof item.value === 'string' ? item.value : null" :display="item.field.display"
                   :alt="item.label" detail :preview="previewImage(item.label)" />
        <div v-else-if="item.source" class="flint-record-media">
          <video v-if="item.preview === 'video'" :src="item.previewSource" controls playsinline preload="metadata" :aria-label="item.label" />
          <audio v-else-if="item.preview === 'audio'" :src="item.source" controls preload="metadata" :aria-label="item.label" />
          <GridImage v-else-if="item.preview === 'image' && item.previewSource !== item.source"
                     :value="item.previewSource" display="image" :alt="item.label" detail :preview="previewImage(item.label, item.primaryURL)" />
          <img v-else-if="item.preview === 'image'" :src="item.source" :alt="item.label" loading="lazy" />
          <a v-if="item.primaryURL" :href="item.primaryURL" target="_blank" rel="noopener">{{ t('Open file') }}</a>
          <a :href="item.source" download>{{ t('Download') }}</a>
        </div>
        <a v-else-if="item.link" :href="item.link" :referrerpolicy="item.field.externalLink ? 'no-referrer' : undefined">
          <RecordValue :field="item.field" :value="item.value" />
        </a>
        <div v-else-if="item.richTextBlocks" class="flint-richtext-detail">
          <template v-for="(block, bi) in item.richTextBlocks" :key="bi">
            <pre v-if="block.type === 'codeBlock'"><code>{{ block.runs.map(r => r.text).join('') }}</code></pre>
            <blockquote v-else-if="block.type === 'blockquote'"><p>
              <span v-for="(run, ri) in block.runs" :key="ri">
                <br v-if="run.hardBreak" />
                <a v-else-if="run.href" :href="run.href" rel="noopener noreferrer" :target="run.href.toLowerCase().startsWith('https://') ? '_blank' : undefined">{{ run.text }}</a>
                <strong v-else-if="run.bold">{{ run.text }}</strong>
                <em v-else-if="run.italic">{{ run.text }}</em>
                <template v-else>{{ run.text }}</template>
              </span>
            </p></blockquote>
            <component :is="'h' + (block.level ?? 2)" v-else-if="block.type === 'heading'">
              <span v-for="(run, ri) in block.runs" :key="ri">
                <br v-if="run.hardBreak" />
                <a v-else-if="run.href" :href="run.href" rel="noopener noreferrer" :target="run.href.toLowerCase().startsWith('https://') ? '_blank' : undefined">{{ run.text }}</a>
                <strong v-else-if="run.bold">{{ run.text }}</strong>
                <em v-else-if="run.italic">{{ run.text }}</em>
                <template v-else>{{ run.text }}</template>
              </span>
            </component>
            <p v-else>
              <template v-if="block.type === 'listItem'">{{ block.ordered ? '• ' : '– ' }}</template>
              <span v-for="(run, ri) in block.runs" :key="ri">
                <br v-if="run.hardBreak" />
                <a v-else-if="run.href" :href="run.href" rel="noopener noreferrer" :target="run.href.toLowerCase().startsWith('https://') ? '_blank' : undefined">{{ run.text }}</a>
                <strong v-else-if="run.bold">{{ run.text }}</strong>
                <em v-else-if="run.italic">{{ run.text }}</em>
                <template v-else>{{ run.text }}</template>
              </span>
            </p>
          </template>
        </div>
        <RecordValue v-else :field="item.field" :value="item.value" />
        <small v-if="item.mime" class="flint-file-meta">{{ item.mime }}</small>
        <small v-if="item.size !== undefined" class="flint-file-meta">{{ recordFileSize(item.size, locale.language) }}</small>
      </dd>
    </div>
  </dl>
</template>
