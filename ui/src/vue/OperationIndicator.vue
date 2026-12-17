<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, shallowRef, watch } from 'vue'

import type { SlotProps } from '../shared/contracts.ts'
import { operationSummary, watchOperationCenter, type OperationCenter } from '../shared/operations.ts'
import '../shared/operations.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<SlotProps>()
const { t, locale } = useLocale()
const watched = shallowRef<OperationCenter>()
const center = computed(() => props.operationsSummary ?? watched.value)
const hint = computed(() => center.value && operationSummary(center.value, locale.value.language))
watch(() => props.operationCenter, (value, _, cleanup) => {
  watched.value = value
  if (value && !props.operationsSummary) cleanup(watchOperationCenter(value, next => { watched.value = next }))
}, { immediate: true })
</script>

<template>
  <Link v-if="center" :href="center.url" class="flint-icon-button flint-operations-link"
        :aria-label="t('My operations')" :aria-description="hint" :title="hint">
    <Icon name="queue" /><span class="flint-operations-label">{{ t('My operations') }}</span>
    <strong v-if="center.unread">{{ center.unread }}</strong>
    <span v-else-if="center.active" class="flint-operations-active" />
  </Link>
</template>
