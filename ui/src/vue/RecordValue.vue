<script setup lang="ts">
import { computed } from 'vue'

import type { Field, FieldValue } from '../shared/contracts.ts'
import { isValidHexColor, normalizeTagList } from '../shared/extraFields.ts'
import '../shared/extraFields.css'
import { display } from '../shared/list.ts'
import { fieldBadge } from '../shared/recordActions.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ field: Field, value?: FieldValue, booleanIcon?: boolean }>()
const { locale } = useLocale()
const badge = computed(() => fieldBadge(props.field, props.value, locale.value.language))
const colorHex = computed(() => props.field.kind === 'color' && typeof props.value === 'string' && isValidHexColor(props.value) ? props.value : '')
const tagsList = computed(() => props.field.kind === 'tags' && Array.isArray(props.value) ? normalizeTagList(props.value) : null)
const kvSummary = computed(() => {
  if (props.field.kind !== 'keyvalue' || !props.value || typeof props.value !== 'object' || Array.isArray(props.value)) return null
  const entries = Object.entries(props.value)
  return entries.length ? entries.map(([k, v]) => `${k}: ${String(v ?? '')}`).join(', ') : '—'
})
const repeaterSummary = computed(() => props.field.kind === 'json_repeater' && Array.isArray(props.value) ? (props.value.length ? `${props.value.length}` : '—') : null)
</script>

<template>
  <span v-if="badge" class="flint-record-badge" :tabindex="badge.tooltip ? 0 : undefined" :data-flint-tooltip="badge.tooltip" :data-tone="badge.tone">{{ badge.label }}</span>
  <span v-else-if="booleanIcon && typeof value === 'boolean'" class="flint-list-boolean" :data-value="String(value)">
    <Icon :name="value ? 'check' : 'close'" />{{ display(value, locale.language) }}
  </span>
  <span v-else-if="colorHex" class="flint-color-badge">
    <span class="flint-color-dot" :style="{ background: colorHex }" aria-hidden="true" />{{ colorHex }}
  </span>
  <span v-else-if="tagsList && tagsList.length" class="flint-tags-chips">
    <span v-for="tag in tagsList" :key="tag" class="flint-tag-chip">{{ tag }}</span>
  </span>
  <template v-else-if="tagsList">—</template>
  <template v-else-if="kvSummary !== null">{{ kvSummary }}</template>
  <template v-else-if="repeaterSummary !== null">{{ repeaterSummary }}</template>
  <template v-else>{{ display(value, locale.language, field.currency, undefined, field.kind) }}</template>
</template>
