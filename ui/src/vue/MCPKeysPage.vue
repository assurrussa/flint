<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, shallowRef, watch } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import { createMCPKeys, mcpKeyView, type MCPKeysScreen } from '../shared/mcpKeys.ts'
import { useLocale } from './locale.ts'
import SettingsFrame from './SettingsFrame.vue'

const props = defineProps<ShellProps & { mcpKeys: MCPKeysScreen }>()
const { locale, t } = useLocale()
const controller = computed(() => createMCPKeys(props.mcpKeys, router))
const state = shallowRef(controller.value.getState())
watch(controller, (active, _, cleanup) => {
  state.value = active.getState()
  cleanup(active.subscribe(() => { state.value = active.getState() }))
  cleanup(active.start())
}, { immediate: true })
const rows = computed(() => state.value.keys.map(key => ({ key, view: mcpKeyView(key, locale.value.language) })))
</script>

<template>
  <SettingsFrame v-bind="props" title="MCP keys" :active-settings-url="mcpKeys.issueUrl"
    :back="mcpKeys.back" :back-label="mcpKeys.backLabel">
    <div class="flint-settings-stack flint-mcp-keys">
      <div class="flint-actions">
        <p class="flint-field-hint">{{ t(mcpKeys.canIssue ? 'Give an AI assistant read-only access to selected resources for 30 days.'
          : 'New keys are unavailable for your account.') }}</p>
        <button v-if="mcpKeys.canIssue && !state.creating && !state.token"
          type="button" class="flint-button" :disabled="state.busy" @click="controller.open">{{ t('Create key') }}</button>
      </div>
      <form v-if="state.creating" class="flint-panel flint-form" method="post" :action="mcpKeys.issueUrl" autocomplete="off"
        :aria-label="t('Create key')" @submit.prevent="controller.submit($event.currentTarget, $event.submitter)">
        <div class="flint-field">
          <label for="mcp-name">{{ t('Key name') }}</label>
          <input id="mcp-name" name="name" maxlength="80" required autofocus>
        </div>
        <fieldset class="flint-mcp-resources flint-field">
          <legend>{{ t('Resources') }}</legend>
          <div v-for="item in mcpKeys.resources" :key="item.key">
            <label><input type="checkbox" name="resources" :value="item.key">{{ item.key }}</label>
            <p v-if="item.list?.length" class="flint-field-hint">{{ t('List fields') }} · {{ item.list.join(', ') }}</p>
            <p v-if="item.detail?.length" class="flint-field-hint">{{ t('Record fields') }} · {{ item.detail.join(', ') }}</p>
            <p v-if="item.filters?.length" class="flint-field-hint">{{ t('Filters') }} · {{ item.filters.join(', ') }}</p>
            <p v-if="item.sorts?.length" class="flint-field-hint">{{ t('Sort fields') }} · {{ item.sorts.join(', ') }}</p>
          </div>
        </fieldset>
        <div class="flint-field">
          <label for="mcp-current">{{ t('Current password') }}</label>
          <input id="mcp-current" name="current" type="password" required autocomplete="current-password">
        </div>
        <div v-if="mcpKeys.codeLabel" class="flint-field">
          <label for="mcp-code">{{ mcpKeys.codeLabel }}</label>
          <input id="mcp-code" name="code" required maxlength="32" autocomplete="one-time-code">
        </div>
        <div class="flint-actions">
          <button type="submit" class="flint-button" :disabled="state.busy">{{ t('Create key') }}</button>
          <button v-if="mcpKeys.sendCodeUrl" type="submit" class="flint-button flint-button-secondary" name="sendCode"
            formnovalidate :disabled="state.busy">{{ t('Send verification code') }}</button>
          <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy" @click="controller.close">{{ t('Cancel') }}</button>
        </div>
      </form>
      <section v-if="state.token" class="flint-panel flint-form" aria-labelledby="mcp-issued">
        <h3 id="mcp-issued">{{ t('Save your key now') }}</h3>
        <p>{{ t('You can only see this key once. Store it in your MCP client’s secret manager.') }}</p>
        <code class="flint-mcp-token" dir="ltr">{{ state.token }}</code>
        <p class="flint-field-hint">{{ t('Set {variable} for the process that runs {command}.',
          { variable: 'FLINT_MCP_TOKEN', command: 'flint:mcp' }) }}</p>
        <div class="flint-actions">
          <button class="flint-button" type="button" autofocus @click="controller.copy">{{ t('Copy key') }}</button>
          <button class="flint-button flint-button-secondary" type="button" @click="controller.close">{{ t('Close') }}</button>
        </div>
      </section>
      <p v-if="state.error" class="flint-field-error" role="alert">{{ t(state.error) }}</p>
      <p v-else-if="state.notice" role="status">{{ t(state.notice) }}</p>
      <ul v-if="rows.length" class="flint-panel flint-mcp-list">
        <li v-for="{key,view} in rows" :key="key.id">
          <div><h3>{{ key.name }}</h3><p>{{ key.resources.join(', ') }}</p></div>
          <div>
            <span class="flint-record-badge" :data-tone="key.status === 'active' ? 'success' : 'neutral'">{{ view.status }}</span>
            <time :datetime="key.createdAt">{{ view.issued }}</time>
            <time :datetime="key.expiresAt">{{ view.expires }}</time>
          </div>
          <button v-if="key.revokeUrl" type="button" class="flint-button flint-button-danger"
            :disabled="state.busy || state.creating || !!state.token" @click="controller.revoke(key)">{{ t('Revoke') }}</button>
        </li>
      </ul>
      <p v-else-if="!state.creating" class="flint-panel flint-section">{{ t('No MCP keys yet.') }}</p>
    </div>
  </SettingsFrame>
</template>
