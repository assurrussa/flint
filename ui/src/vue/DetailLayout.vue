<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Field, FormLayout } from '../shared/contracts.ts'
import { arrangeFields, moveTab, watchFormTabs } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import FieldGroup from './FieldGroup.vue'
import { useRelations } from './relations.ts'
import { relationLabel } from '../shared/relations.ts'
import RelationPanel from './RelationPanel.vue'
import HistoryPanel from './HistoryPanel.vue'
import { historyTab } from '../shared/history.ts'

const props = defineProps<{ layout?: FormLayout, fields: Field[], relationsUrl?: string, historyUrl?: string, refreshRecord: () => void }>()
const { manages, refresh } = useRelations(props.relationsUrl)
const { t, locale } = useLocale()
const sections = computed(() => arrangeFields(props.fields, locale.value.language, props.layout))
const selected = ref(sections.value[0]!.key)
const active = computed(() => sections.value.find(section => section.key === selected.value) ?? sections.value[0]!)
const relation = computed(() => manages.value.relations.find(tab => tab.key === selected.value))
const history = computed(() => !!props.historyUrl && selected.value === historyTab)
const tabs = computed(() => sections.value.length > 1 || manages.value.relations.length > 0 || !!props.historyUrl)
const strip = ref<HTMLElement>()
watch(strip, (el, _, cleanup) => { if (el) cleanup(watchFormTabs(el)) }, { flush: 'post' })
</script>

<template>
  <slot v-if="!layout && !tabs && !manages.failed" :group="active.groups[0]!" />
  <template v-else>
    <div v-if="tabs" ref="strip" role="tablist" :aria-label="t('Form sections')" class="flint-form-tabs"
         @keydown="moveTab($event, key => selected = key)">
      <button v-for="(section, i) in sections" :key="section.key" type="button" role="tab" :data-flint-tooltip="section.tooltip" :id="'flint-detail-tab-' + i"
              aria-controls="flint-detail-section" :aria-selected="!relation && !history && section === active" :tabindex="!relation && !history && section === active ? 0 : -1"
              :value="section.key" @click="selected = section.key">{{ section.label }}</button>
      <button v-for="tab in manages.relations" :key="tab.key" type="button" role="tab" :id="'related-tab-' + tab.key"
        :aria-controls="'related-panel-' + tab.key" :aria-selected="tab.key === selected"
        :tabindex="tab.key === selected ? 0 : -1" :value="tab.key" @click="selected = tab.key">{{ relationLabel(tab) }}</button>
      <button v-if="historyUrl" type="button" role="tab" id="flint-history-tab" :value="historyTab" aria-controls="flint-history"
              :aria-selected="history" :tabindex="history ? 0 : -1" @click="selected = historyTab">{{ t('History') }}</button>
    </div>
    <div v-if="historyUrl" id="flint-history" role="tabpanel" :hidden="!history" aria-labelledby="flint-history-tab">
      <HistoryPanel v-if="history" :key="historyUrl + locale.language" :url="historyUrl" :refresh="refreshRecord" />
    </div>
    <button v-if="manages.failed" class="flint-button flint-button-secondary" type="button" @click="refresh">{{ t('Reload records') }}</button>
    <RelationPanel v-for="tab in manages.relations" :key="tab.url" :tab="tab" :active="tab === relation" :refresh="refresh" />
    <div :hidden="!!relation || history" :key="active.key" id="flint-detail-section" :role="tabs ? 'tabpanel' : undefined"
         :aria-labelledby="tabs ? 'flint-detail-tab-' + sections.indexOf(active) : undefined">
      <FieldGroup v-for="(group, n) in active.groups" :key="n" :group="group"><slot :group="group" /></FieldGroup>
    </div>
  </template>
</template>
