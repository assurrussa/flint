<script setup lang="ts">
import { missingReads, type MCPResourcesProps } from '../shared/mcpSettings.ts'
import { useLocale } from './locale.ts'

defineProps<MCPResourcesProps>()
const { t } = useLocale()
</script>

<template>
  <fieldset class="flint-mcp-resources flint-field" :disabled="state.busy">
    <legend>{{ t('Resources') }}</legend>
    <div v-for="item in options" :key="item.key">
      <label><input type="checkbox" name="resources" :value="item.key" :checked="state.resources.includes(item.key)"
        @change="select('resources', item.key, ($event.currentTarget as HTMLInputElement).checked)">{{ item.key }}</label>
      <p v-if="item.list?.length" class="flint-field-hint">{{ t('List fields') }} · {{ item.list.join(', ') }}</p>
      <p v-if="item.detail?.length" class="flint-field-hint">{{ t('Record fields') }} · {{ item.detail.join(', ') }}</p>
      <p v-if="item.filters?.length" class="flint-field-hint">{{ t('Filters') }} · {{ item.filters.join(', ') }}</p>
      <p v-if="item.sorts?.length" class="flint-field-hint">{{ t('Sort fields') }} · {{ item.sorts.join(', ') }}</p>
      <div v-if="state.resources.includes(item.key)" class="flint-mcp-grants">
        <template v-if="item.proposeCreate?.length">
          <label><input type="checkbox" name="proposeCreate" :value="item.key" :checked="state.proposeCreate.includes(item.key)"
            :disabled="!!missingReads(item, state.resources).length"
            @change="select('proposeCreate', item.key, ($event.currentTarget as HTMLInputElement).checked)">
            {{ t('Allow creation proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeCreate.join(', ') }) }}
          </label>
          <p v-if="missingReads(item, state.resources).length" class="flint-field-hint">
            {{ t('Select {resources} to allow creation proposals.', { resources: missingReads(item, state.resources).join(', ') }) }}
          </p>
        </template>
        <label v-if="item.proposeUpdate?.length">
          <input type="checkbox" name="proposeUpdate" :value="item.key" :checked="state.proposeUpdate.includes(item.key)"
            @change="select('proposeUpdate', item.key, ($event.currentTarget as HTMLInputElement).checked)">
          {{ t('Allow update proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeUpdate.join(', ') }) }}
        </label>
      </div>
    </div>
  </fieldset>
</template>
