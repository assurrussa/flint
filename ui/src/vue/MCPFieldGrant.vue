<script setup lang="ts">
import { ref } from 'vue'
import type { MCPResourceOption } from '../shared/mcpSettings.ts'
import { useLocale } from './locale.ts'

defineProps<{ item: MCPResourceOption, field: string }>()
const { t } = useLocale()
const mode = ref('review')
</script>

<template>
  <div class="flint-mcp-mode">
    <label>{{ t('Access to {field}', { field }) }}
      <select v-model="mode" :name="JSON.stringify([item.key, field, 'mode'])">
        <option value="none">{{ t('No updates') }}</option>
        <option value="review">{{ t('Require approval') }}</option>
        <option v-if="item.directUpdate?.includes(field)" value="direct">{{ t('Write directly') }}</option>
      </select>
    </label>
    <label v-if="mode !== 'none' && item.bulkUpdate?.includes(field)">{{ t('Batch mode for {field}', { field }) }}
      <select :name="JSON.stringify([item.key, field, 'batch'])">
        <option value="single">{{ t('One record only') }}</option>
        <option value="bulk">{{ t('Up to 100 records') }}</option>
        <option v-if="item.queueUpdate?.includes(field)" value="queue">{{ t('Allow background batches') }}</option>
      </select>
    </label>
  </div>
</template>
