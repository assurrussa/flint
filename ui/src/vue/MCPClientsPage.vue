<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, shallowRef, watch } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { createMCPClients, grantView, type MCPClientsScreen } from '../shared/mcpClients.ts'
import { useLocale } from './locale.ts'
import MCPDuration from './MCPDuration.vue'
import MCPResources from './MCPResources.vue'
import SettingsFrame from './SettingsFrame.vue'

const props = defineProps<ShellProps & { mcpClients: MCPClientsScreen }>()
const { locale, t } = useLocale()
const controller = computed(() => createMCPClients(props.mcpClients, router))
const state = shallowRef(controller.value.getState())
watch(controller, (active, _, cleanup) => {
  state.value = active.getState()
  cleanup(active.subscribe(() => { state.value = active.getState() }))
  cleanup(active.start())
}, { immediate: true })
const rows = computed(() => state.value.grants.map(grant => ({ grant, view: grantView(grant, locale.value.language) })))
const idle = computed(() => !state.value.client && !state.value.busy)
</script>

<template>
  <SettingsFrame v-bind="props" title="MCP clients" :active-settings-url="mcpClients.issueUrl"
    :back="mcpClients.back" :back-label="mcpClients.backLabel">
    <div class="flint-settings-stack flint-mcp-keys">
      <div class="flint-actions">
        <p class="flint-field-hint">{{ t(!mcpClients.canIssue ? 'Your account cannot grant new access.'
          : mcpClients.previousUrl ? 'Grant access on the first page.'
          : mcpClients.proposalsUrl ? 'Choose what this client can do and when access expires.'
          : 'Give an AI assistant read-only access to selected resources.') }}</p>
        <Link v-if="mcpClients.proposalsUrl && idle" class="flint-button flint-button-secondary" :href="mcpClients.proposalsUrl">{{ t('MCP proposals') }}</Link>
        <template v-if="mcpClients.canIssue && idle">
          <Link v-if="mcpClients.previousUrl" class="flint-button flint-button-secondary" :href="mcpClients.issueUrl">{{ t('First page') }}</Link>
          <button v-else type="button" class="flint-button" @click="controller.open">{{ t('Grant access') }}</button>
        </template>
      </div>
      <p class="flint-field-hint">{{ t('MCP server URL') }} · <code dir="ltr">{{ mcpClients.resourceUrl }}</code></p>
      <form v-if="state.client" class="flint-panel flint-form" method="post" :action="mcpClients.issueUrl" autocomplete="off"
        :aria-label="t('Grant access')" @submit.prevent="controller.submit($event.currentTarget, $event.submitter)">
        <div class="flint-field">
          <label for="mcp-client">{{ t('MCP client') }}</label>
          <select id="mcp-client" name="clientId" :value="state.client.id" :disabled="state.busy" autofocus
            @change="controller.choose(($event.currentTarget as HTMLSelectElement).value)">
            <option v-for="client in mcpClients.clients" :key="client.id" :value="client.id">{{ client.name }} · {{ client.id }}</option>
          </select>
          <p class="flint-field-hint">{{ t('This replaces any previous access for this client on all devices.') }}</p>
        </div>
        <MCPDuration v-if="mcpClients.lifetime" :policy="mcpClients.lifetime" />
        <MCPResources :options="state.client.resources" :state="state" :select="controller.select" />
        <div class="flint-field">
          <label for="mcp-current">{{ t('Current password') }}</label>
          <input :key="state.client.id" id="mcp-current" name="current" type="password" required autocomplete="current-password">
        </div>
        <div v-if="mcpClients.codeLabel" class="flint-field">
          <label for="mcp-code">{{ localized(locale.language, mcpClients.codeLabel, mcpClients.codeLabels) }}</label>
          <input :key="state.client.id" id="mcp-code" name="code" required maxlength="32" autocomplete="one-time-code">
        </div>
        <div class="flint-actions">
          <button type="submit" class="flint-button" :disabled="state.busy">{{ t('Grant access') }}</button>
          <button v-if="mcpClients.sendCodeUrl" type="submit" class="flint-button flint-button-secondary" name="sendCode"
            formnovalidate :disabled="state.busy">{{ t('Send verification code') }}</button>
          <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy" @click="controller.close">{{ t('Cancel') }}</button>
        </div>
      </form>
      <p v-if="state.error" class="flint-field-error" role="alert">{{ t(state.error) }}</p>
      <p v-else-if="state.notice" role="status">{{ t(state.notice) }}</p>
      <ul v-if="rows.length" class="flint-panel flint-mcp-list">
        <li v-for="{ grant, view } in rows" :key="grant.id">
          <div>
            <h3>{{ grant.name }}</h3><p>{{ grant.clientId }}</p>
            <p>{{ grant.resources.join(', ') }}</p>
            <p v-if="view.create">{{ t('Creation proposals') }} · {{ view.create }}</p>
            <p v-if="view.summary">{{ t('Order summaries') }} · {{ view.summary }}</p>
            <p v-if="view.directCreate">{{ t('Direct creation') }} · {{ view.directCreate }}</p>
            <p v-if="view.direct">{{ t('Direct updates') }} · {{ view.direct }}</p>
            <p v-if="view.bulk">{{ t('Bulk updates') }} · {{ view.bulk }}</p>
            <p v-if="view.queue">{{ t('Background updates') }} · {{ view.queue }}</p>
            <p v-if="view.update">{{ t('Update proposals') }} · {{ view.update }}</p>
          </div>
          <div>
            <span class="flint-record-badge" :data-tone="view.tone">{{ view.status }}</span>
            <time :datetime="grant.createdAt">{{ view.issued }}</time>
            <time :datetime="grant.expiresAt">{{ view.expires }}</time>
            <time v-if="grant.lastUsedAt" :datetime="grant.lastUsedAt">{{ view.lastUsed }}</time>
            <p v-else>{{ view.lastUsed }}</p>
          </div>
          <button v-if="grant.revokeUrl" type="button" class="flint-button flint-button-danger"
            :disabled="!idle" @click="controller.revoke(grant)">{{ t('Revoke') }}</button>
        </li>
      </ul>
      <p v-else-if="!state.client" class="flint-panel flint-section">{{ t('No MCP clients have been granted access yet.') }}</p>
      <nav v-if="idle && (mcpClients.previousUrl || state.nextUrl)" class="flint-pagination" :aria-label="t('Pagination')">
        <Link v-if="mcpClients.previousUrl" :href="mcpClients.previousUrl" class="flint-button flint-button-secondary">{{ t('Previous') }}</Link>
        <Link v-if="state.nextUrl" :href="state.nextUrl" class="flint-button flint-button-secondary">{{ t('Next') }}</Link>
      </nav>
    </div>
  </SettingsFrame>
</template>
