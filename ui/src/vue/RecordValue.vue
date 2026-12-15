<script setup lang="ts">
import { computed } from 'vue'

import type { Field, FieldValue } from '../shared/contracts.ts'
import { display } from '../shared/list.ts'
import { fieldBadge } from '../shared/recordActions.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ field: Field, value?: FieldValue }>()
const { locale } = useLocale()
const badge = computed(() => fieldBadge(props.field, props.value, locale.value.language))
</script>

<template>
  <span v-if="badge" class="flint-record-badge" :data-tone="badge.tone">{{ badge.label }}</span>
  <template v-else>{{ display(value, locale.language, field.currency, undefined, field.kind) }}</template>
</template>
