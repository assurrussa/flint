<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Field, FormLayout } from '../shared/contracts.ts'
import { arrangeFields, moveTab } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import FieldGroup from './FieldGroup.vue'

const props = defineProps<{ layout?: FormLayout, fields: Field[] }>()
const { t, locale } = useLocale()
const sections = computed(() => arrangeFields(props.fields, locale.value.language, props.layout))
const selected = ref(sections.value[0]!.key)
const active = computed(() => sections.value.find(section => section.key === selected.value) ?? sections.value[0]!)
const tabs = computed(() => sections.value.length > 1)
</script>

<template>
  <slot v-if="!layout" :group="active.groups[0]!" />
  <template v-else>
    <div v-if="tabs" role="tablist" :aria-label="t('Form sections')" class="flint-form-tabs"
         @keydown="moveTab($event, key => selected = key)">
      <button v-for="(section, i) in sections" :key="section.key" type="button" role="tab" :id="'flint-detail-tab-' + i"
              aria-controls="flint-detail-section" :aria-selected="section === active" :tabindex="section === active ? 0 : -1"
              :value="section.key" @click="selected = section.key">{{ section.label }}</button>
    </div>
    <div :key="active.key" id="flint-detail-section" :role="tabs ? 'tabpanel' : undefined"
         :aria-labelledby="tabs ? 'flint-detail-tab-' + sections.indexOf(active) : undefined">
      <FieldGroup v-for="(group, n) in active.groups" :key="n" :group="group"><slot :group="group" /></FieldGroup>
    </div>
  </template>
</template>
