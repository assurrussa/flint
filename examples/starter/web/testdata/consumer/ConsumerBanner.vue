<script setup lang="ts">
import { computed } from 'vue'
import { Panel, type SlotProps } from '@assurrussa/flint-vue'

interface BannerData {
  label: string
}

const props = defineProps<SlotProps<BannerData>>()
const text = computed(() => {
  const parts = [props.data?.label ?? 'Consumer slot']
  if (props.resource?.key) parts.push(`resource:${props.resource.key}`)
  if (props.record?.id) parts.push(`record:${props.record.id}`)
  if (props.mode) parts.push(`mode:${props.mode}`)
  return parts.join(' · ')
})
</script>

<template>
  <Panel :padded="false">
    <div :data-consumer-slot="props.data?.label ?? 'slot'" style="padding: 0.5rem 0.75rem; margin-block: 0.5rem">
      <strong>{{ text }}</strong>
    </div>
  </Panel>
</template>
