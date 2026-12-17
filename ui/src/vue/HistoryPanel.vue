<script setup lang="ts">
import { computed, useId, nextTick, onMounted, onScopeDispose, shallowRef } from 'vue'
import { createHistory, eventActor, eventTime, eventTitle, versionLabel } from '../shared/history.ts'
import { useLocale } from './locale.ts'
import HistoryChange from './HistoryChange.vue'
import '../shared/history.css'

const props = defineProps<{ url: string, refresh: () => void }>()
const { locale, t } = useLocale()
const history = createHistory(props.url, props.refresh)
const prefix = useId()
async function review(event: Event, version?: string) {
  const row = (event.currentTarget as HTMLElement).closest('li')
  if (version) await history.preview(version)
  else history.cancel()
  await nextTick()
  row?.querySelector<HTMLElement>(version ? '[role="group"] :is(input, button):enabled' : '[data-preview]')?.focus()
}
const state = shallowRef(history.getState())
const versions = computed(() => state.value.page?.entries.filter(entry => entry.version) ?? [])
const sides = ['from', 'to'] as const
const secondary = 'flint-button flint-button-secondary'
onScopeDispose(history.subscribe(() => { state.value = history.getState() }))
onMounted(() => void history.load())
</script>

<template>
  <section class="flint-history" :aria-label="t('History')" :aria-busy="state.busy">
    <p v-if="state.notice" role="status">{{ t(state.notice) }}</p>
    <div v-if="state.error" role="alert">
      <p>{{ t(state.error) }}</p>
      <button type="button" :class="secondary" @click="history.load()">{{ t('Reload records') }}</button>
    </div>
    <div v-if="state.page?.compareUrl && versions.length > 1" class="flint-history-compare">
      <div v-for="side in sides" :key="side" class="flint-field">
        <label :for="'compare-' + side">{{ t(side === 'from' ? 'Before' : 'After') }}</label>
        <select :id="'compare-' + side" :value="state[side]" :disabled="state.busy"
                @change="history.select(side, ($event.currentTarget as HTMLSelectElement).value)">
          <option v-for="entry in versions" :key="entry.id" :value="entry.id">{{ versionLabel(entry, locale.language) }}</option>
        </select>
      </div>
      <button type="button" :class="secondary" :disabled="state.busy || state.from === state.to"
              @click="history.compare()">{{ t('Compare') }}</button>
    </div>
    <div v-if="state.comparison" class="flint-history-review" role="region" :aria-label="t('Version comparison')">
      <strong>{{ t('Version comparison') }}</strong>
      <HistoryChange v-for="(change, i) in state.comparison" :key="i" :change="change" />
      <p v-if="!state.comparison.length">{{ t('No differences.') }}</p>
      <button type="button" :class="secondary" @click="history.cancel">{{ t('Close') }}</button>
    </div>
    <p v-if="state.page && !state.page.entries.length">{{ t('No events found.') }}</p>
    <ol v-if="state.page" class="flint-history-feed">
      <li v-for="entry in state.page.entries" :key="entry.id">
        <div class="flint-history-meta">
          <time :datetime="entry.createdAt">{{ eventTime(entry, locale.language) }}</time>
          <span v-if="entry.version">{{ versionLabel(entry, locale.language) }}</span>
        </div>
        <strong>{{ eventTitle(entry, locale.language) }}</strong>
        <span class="flint-history-actor">{{ eventActor(entry, locale.language) }}</span>
        <HistoryChange v-for="(change, i) in entry.changes" :key="i" :change="change" />
        <div v-if="state.preview?.version === entry.id" class="flint-history-review" role="group" :aria-label="t('Restore preview')">
          <strong>{{ t('Restore preview') }}</strong>
          <p>{{ t(state.preview.changes.length ? 'Select fields to save as a new version.' : 'No fields are available to restore.') }}</p>
          <label v-for="(change, i) in state.preview.changes" :key="i">
            <input type="checkbox" :checked="state.preview?.fields.includes(change.key)" :disabled="state.busy"
                   :aria-label="change.label" :aria-describedby="prefix + i" @change="history.toggle(change.key)" />
            <HistoryChange proposed :id="prefix + i" :change="change" />
          </label>
          <div class="flint-actions">
            <button type="button" :class="secondary" :disabled="state.busy" @click="review($event)">{{ t('Cancel') }}</button>
            <button type="button" class="flint-button" :disabled="state.busy || !state.preview.fields.length"
                    @click="history.restore()">{{ t('Restore selected fields') }}</button>
          </div>
        </div>
        <button v-else-if="entry.version && state.page.restoreUrl && (!entry.revision || entry.revision !== state.page.revision)"
                type="button" :class="secondary" :disabled="state.busy"
                data-preview="" @click="review($event, entry.id)">{{ t('Preview restoration') }}</button>
      </li>
    </ol>
    <p v-if="state.busy" role="status">{{ t(state.writing ? 'Restoring fields…' : 'Loading records…') }}</p>
    <button v-if="state.page?.next" type="button" :class="secondary" :disabled="state.busy"
            @click="history.load(state.page.next)">{{ t('Load more') }}</button>
  </section>
</template>
