<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, shallowRef, watch } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import { changeView, createMCPReview, proposalView, type MCPProposalsScreen } from '../shared/mcpProposals.ts'
import '../shared/mcpProposals.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { mcpProposals: MCPProposalsScreen }>()
const { locale, t } = useLocale()
const controller = computed(() => createMCPReview(props.mcpProposals.reviewUrl))
const state = shallowRef(controller.value.getState())
watch([controller, () => locale.value.language], ([active], _, cleanup) => {
  state.value = active.getState()
  cleanup(active.subscribe(() => { state.value = active.getState() }))
  const stop = active.start()
  if (stop) cleanup(stop)
}, { immediate: true })
const title = computed(() => t(props.mcpProposals.reviewUrl ? 'Review proposal' : 'MCP proposals'))
const rows = computed(() => props.mcpProposals.items.map(item => ({ item, view: proposalView(item, locale.value.language) })))
const review = computed(() => state.value.review)
const details = computed(() => review.value && proposalView(review.value, locale.value.language))
const changes = computed(() => review.value?.changes.map(item => changeView(item, locale.value.language)) ?? [])
</script>

<template>
  <Shell v-bind="props" :title="title">
    <header class="flint-heading flint-proposal-heading">
      <h1>{{ title }}</h1>
      <Link :href="mcpProposals.back" class="flint-button flint-button-secondary">
        <Icon name="back" />{{ t(mcpProposals.backLabel || (mcpProposals.reviewUrl ? 'MCP proposals' : 'MCP keys')) }}
      </Link>
    </header>
    <template v-if="!mcpProposals.reviewUrl">
      <ul v-if="rows.length" class="flint-panel flint-operations">
        <li v-for="{item, view} in rows" :key="item.proposalId" :data-proposal-id="item.proposalId">
          <div>
            <h2>{{ view.operation }} · {{ view.record }}</h2>
            <small>{{ view.source }}</small>
            <small><time :datetime="item.createdAt">{{ view.created }}</time></small>
          </div>
          <div>
            <span class="flint-record-badge" :data-tone="view.tone">{{ view.status }}</span>
            <small v-if="item.status === 'pending'"><time :datetime="item.expiresAt">{{ view.expires }}</time></small>
          </div>
          <div class="flint-actions"><Link class="flint-button flint-button-secondary" :href="item.reviewPath">{{ t('View') }}</Link></div>
        </li>
      </ul>
      <p v-else class="flint-panel flint-section">{{ t('No proposals yet.') }}</p>
      <nav v-if="mcpProposals.previousUrl || mcpProposals.nextUrl" class="flint-pagination" :aria-label="t('Pagination')">
        <Link v-if="mcpProposals.previousUrl" class="flint-button flint-button-secondary" :href="mcpProposals.previousUrl">{{ t('Previous') }}</Link>
        <Link v-if="mcpProposals.nextUrl" class="flint-button flint-button-secondary" :href="mcpProposals.nextUrl">{{ t('Next') }}</Link>
      </nav>
    </template>
    <div v-if="state.error" class="flint-actions">
      <p role="alert" class="flint-field-error">{{ t(state.error) }}</p>
      <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy" @click="controller.refresh">{{ t('Refresh') }}</button>
    </div>
    <p v-if="state.busy && !review" role="status">{{ t('Loading proposal…') }}</p>
    <article v-if="review && details" class="flint-panel flint-section flint-proposal" :aria-busy="state.busy">
      <header>
        <div><h2>{{ review.title || details.record }}</h2><p>{{ details.operation }} · {{ details.record }}</p></div>
        <span role="status" class="flint-record-badge" :data-tone="details.tone">{{ details.status }}</span>
      </header>
      <p>{{ details.source }} · <time :datetime="review.createdAt">{{ details.created }}</time></p>
      <p v-if="review.status === 'pending'">
        <time :datetime="review.expiresAt">{{ details.expires }}</time>
        <strong v-if="state.remaining">{{ t('Time left · {time}', { time: state.remaining }) }}</strong>
      </p>
      <table v-if="changes.length">
        <caption>{{ t('Proposal fields ({count})', { count: changes.length }) }}</caption>
        <thead><tr>
          <th scope="col">{{ t('Field') }}</th>
          <th v-if="review.operation === 'update'" scope="col">{{ t('Before') }}</th>
          <th scope="col">{{ t(review.status === 'applied' ? 'After' : 'Proposed value') }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="row in changes" :key="row.field">
            <th scope="row">{{ row.label }}</th>
            <td v-if="review.operation === 'update'"><span aria-hidden="true">{{ t('Before') }}</span><bdi>{{ row.before }}</bdi></td>
            <td><span aria-hidden="true">{{ t(review.status === 'applied' ? 'After' : 'Proposed value') }}</span><bdi>{{ row.after }}</bdi></td>
          </tr>
        </tbody>
      </table>
      <p v-if="review.status === 'stale' || review.status === 'expired'">{{ t('Ask your assistant for a new proposal.') }}</p>
      <p v-if="state.canApply">{{ t('Applying saves all proposed changes together.') }}</p>
      <div v-if="state.canApply || state.canReject" class="flint-actions">
        <button v-if="state.canApply" type="button" class="flint-button" :disabled="state.busy" @click="controller.decide('apply')">{{ t('Apply') }}</button>
        <button v-if="state.canReject" type="button" class="flint-button flint-button-secondary" :disabled="state.busy" @click="controller.decide('reject')">{{ t('Reject') }}</button>
      </div>
    </article>
  </Shell>
</template>
