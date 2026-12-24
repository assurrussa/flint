<script setup lang="ts">
import { computed, h, type Component, type VNodeChild } from 'vue'
import registeredFields from 'virtual:flint-fields'

import GridImage from '../datagrid/vue/GridImage.vue'
import type { Field, ListRecord, Resource } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { recordFieldHref, recordFilePreviewURL, recordFileSize, recordMediaSource } from '../shared/recordDetail.ts'
import { parseRichTextBlocks, type RichTextInlineRun } from '../shared/richTextLinks.ts'
import { useLocale } from './locale.ts'
import RecordValue from './RecordValue.vue'
import Tooltip from './Tooltip.vue'

function RichTextRuns(props: { runs: RichTextInlineRun[] }): VNodeChild {
  return props.runs.map((run, idx) => {
    if (run.hardBreak) return h('br', { key: idx })
    let node: VNodeChild = run.text
    if (run.italic) node = h('em', null, node)
    if (run.bold) node = h('strong', null, node)
    if (run.href) {
      const external = run.href.toLowerCase().startsWith('https://')
      node = h('a', { href: run.href, rel: 'noopener noreferrer', target: external ? '_blank' : undefined }, node)
    }
    return h('span', { key: idx }, node)
  })
}
RichTextRuns.props = ['runs']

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
            <blockquote v-else-if="block.type === 'blockquote'"><p><RichTextRuns :runs="block.runs" /></p></blockquote>
            <component :is="'h' + (block.level ?? 2)" v-else-if="block.type === 'heading'"><RichTextRuns :runs="block.runs" /></component>
            <table v-else-if="block.type === 'table' && block.rows?.length">
              <thead v-if="block.rows[0].every(cell => cell.header)">
                <tr>
                  <th v-for="(cell, ci) in block.rows[0]" :key="ci"><RichTextRuns :runs="cell.runs" /></th>
                </tr>
              </thead>
              <tbody v-if="(block.rows[0].every(cell => cell.header) ? block.rows.slice(1) : block.rows).length">
                <tr v-for="(row, ri) in (block.rows[0].every(cell => cell.header) ? block.rows.slice(1) : block.rows)" :key="ri">
                  <component :is="cell.header ? 'th' : 'td'" v-for="(cell, ci) in row" :key="ci"><RichTextRuns :runs="cell.runs" /></component>
                </tr>
              </tbody>
            </table>
            <p v-else>
              <template v-if="block.type === 'listItem'">{{ block.ordered ? '• ' : '– ' }}</template>
              <RichTextRuns :runs="block.runs" />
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
