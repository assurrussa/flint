<script setup lang="ts">
import MCPFieldGrant from './MCPFieldGrant.vue'
import { useId } from 'vue'

import { missingReads, type MCPResourcesProps } from '../shared/mcpSettings.ts'
import '../shared/mcpResources.css'
import { useLocale } from './locale.ts'

defineProps<MCPResourcesProps>()
const { t } = useLocale()
const id = useId()
</script>

<template>
  <fieldset class="flint-mcp-resources flint-field" :disabled="state.busy">
    <legend>{{ t('Resources') }}</legend>
    <p aria-live="polite">{{ t('Read access · {count} of {total} resources', { count: state.resources.length, total: options.length }) }}</p>
    <div v-for="(item, index) in options" :key="item.key">
      <label><input type="checkbox" name="resources" :value="item.key" :checked="state.resources.includes(item.key)"
        @change="select('resources', item.key, ($event.currentTarget as HTMLInputElement).checked)">{{ item.key }}</label>
      <p v-if="item.list?.length" class="flint-field-hint">{{ t('List fields') }} · {{ item.list.join(', ') }}</p>
      <p v-if="item.detail?.length" class="flint-field-hint">{{ t('Record fields') }} · {{ item.detail.join(', ') }}</p>
      <p v-if="item.filters?.length" class="flint-field-hint">{{ t('Filters') }} · {{ item.filters.join(', ') }}</p>
      <p v-if="item.sorts?.length" class="flint-field-hint">{{ t('Sort fields') }} · {{ item.sorts.join(', ') }}</p>
      <div v-if="state.resources.includes(item.key)" class="flint-mcp-grants">
        <label v-if="item.summary?.length">
          <input type="checkbox" name="summary" :value="item.key" :checked="state.summary.includes(item.key)"
            @change="select('summary', item.key, ($event.currentTarget as HTMLInputElement).checked)">
          {{ t('Count matching rows and sum {fields}', { fields: item.summary.join(', ') }) }}
        </label>
        <template v-if="item.proposeCreate?.length">
          <label><input type="checkbox" name="proposeCreate" :value="item.key" :checked="state.proposeCreate.includes(item.key)"
            :disabled="!!missingReads(item, state.resources).length"
            :aria-describedby="missingReads(item, state.resources).length ? id + '-' + index : undefined"
            @change="select('proposeCreate', item.key, ($event.currentTarget as HTMLInputElement).checked)">
            {{ t('Allow creation proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeCreate.join(', ') }) }}
          </label>
          <template v-if="state.proposeCreate.includes(item.key)">
            <div v-for="field in item.proposeCreate" :key="field" class="flint-mcp-mode">
              <label>{{ t('Create with {field}', { field }) }}
                <select :name="JSON.stringify([item.key, field, 'create'])">
                  <option value="review">{{ t('Require approval') }}</option>
                  <option v-if="!item.requiredCreate?.includes(field)" value="none">{{ t('Exclude field') }}</option>
                  <option v-if="item.directCreate?.includes(field)" value="direct">{{ t('Write directly') }}</option>
                </select>
              </label>
            </div>
          </template>
          <p v-if="missingReads(item, state.resources).length" :id="id + '-' + index" class="flint-field-hint">
            {{ t('Select {resources} to allow creation proposals.', { resources: missingReads(item, state.resources).join(', ') }) }}
          </p>
        </template>
        <label v-if="item.proposeUpdate?.length">
          <input type="checkbox" name="proposeUpdate" :value="item.key" :checked="state.proposeUpdate.includes(item.key)"
            @change="select('proposeUpdate', item.key, ($event.currentTarget as HTMLInputElement).checked)">
          {{ t('Allow update proposals for {resource} ({fields})', { resource: item.key, fields: item.proposeUpdate.join(', ') }) }}
        </label>
        <template v-if="state.proposeUpdate.includes(item.key)">
          <MCPFieldGrant v-for="field in item.proposeUpdate" :key="field" :item="item" :field="field" />
        </template>
      </div>
    </div>
  </fieldset>
</template>
