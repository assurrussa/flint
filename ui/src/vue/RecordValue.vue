<script setup lang="ts">
import { computed } from 'vue'

import type { Field, FieldValue } from '../shared/contracts.ts'
import { display } from '../shared/list.ts'
import { fieldBadge } from '../shared/recordActions.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ field: Field, value?: FieldValue, booleanIcon?: boolean }>()
const { locale } = useLocale()
const badge = computed(() => fieldBadge(props.field, props.value, locale.value.language))
</script>

<template>
  <span v-if="badge" class="flint-record-badge" :tabindex="badge.tooltip ? 0 : undefined" :data-flint-tooltip="badge.tooltip" :data-tone="badge.tone">{{ badge.label }}</span>
  <span v-else-if="booleanIcon && typeof value === 'boolean'" class="flint-list-boolean" :data-value="String(value)">
    <Icon :name="value ? 'check' : 'close'" />{{ display(value, locale.language) }}
  </span>
  <template v-else>{{ display(value, locale.language, field.currency, undefined, field.kind) }}</template>
</template>
