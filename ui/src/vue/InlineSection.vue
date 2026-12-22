<script setup lang="ts">
import { computed, ref, nextTick, watch } from 'vue'
import { inlineKey, inlineSummary, type InlineProps } from '../shared/inlineSection.ts'
import Icon from './Icon.vue'
import Tooltip from './Tooltip.vue'
import Rating from './Rating.vue'
import { useLocale } from './locale.ts'

const props = defineProps<InlineProps>()
const emit = defineEmits<{ cancel: [], save: [], change: [key: string, value: string] }>()
const { t, locale } = useLocale()
const open = ref(false)
const root = ref<HTMLDivElement>()
const expanded = computed(() => open.value || props.conflict || props.dirty || props.failed)
const summary = computed(() => inlineSummary(props, locale.value.language))
watch(() => props.section.snapshot, () => { if (!props.dirty) open.value = false })
function edit() {
  open.value = true
  void nextTick(() => root.value?.querySelector<HTMLElement>('input:enabled,textarea:enabled,select:enabled')?.focus())
}
function discard() {
  if (props.saving || props.stopped) return
  emit('cancel')
  open.value = false
  void nextTick(() => root.value?.querySelector('button')?.focus())
}
function select(value: string) {
  const key = props.fields[0]?.key
  if (key) {
    emit('change', key, value)
    emit('save')
  }
}
</script>

<template>
  <div ref="root" class="flint-inline-section flint-field-group" :data-inline-section="section.key"
       @keydown="expanded && inlineKey($event, discard, () => emit('save'))">
    <div v-if="!expanded || (summary.rating && saving)" class="flint-inline-summary">
      <strong>{{ title }}<Tooltip v-if="summary.tooltip" v-slot="{ id: tipID }" :text="t(summary.tooltip)">
        <span tabindex="0" class="flint-field-tip" :aria-label="title" :aria-describedby="tipID">ⓘ</span>
      </Tooltip></strong>
      <Rating v-if="summary.rating" v-bind="summary.rating" @change="select" />
      <template v-else>
        <span>{{ summary.text }}</span>
        <button type="button" class="flint-icon-button" :disabled="stopped"
                :aria-label="t('Edit {title}', { title })" @click="edit"><Icon name="pencil" /></button>
      </template>
    </div>
    <template v-else>
      <div class="flint-inline-summary">
        <strong>{{ title }}</strong><span />
        <button type="button" class="flint-icon-button" :disabled="saving || stopped"
                :aria-label="t('Cancel {title}', { title })" @click="discard"><Icon name="close" /></button>
      </div>
      <slot />
    </template>
  </div>
</template>
