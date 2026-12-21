<script setup lang="ts">
import { ref, watch } from 'vue'

import { preparationPath } from '../shared/icons.ts'
import type { ResourceInspection } from '../shared/inspector.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ report: ResourceInspection, position: 'header' | 'footer' }>()
const { t } = useLocale()
const open = ref(false)
watch(() => props.report.source, () => { open.value = false })
</script>

<template>
  <section v-if="position === 'header'" class="flint-preparation" data-flint-diagnostic data-position="header"
    :title="t('Page preparation')" :aria-label="t('SQL Inspector overview')">
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path :d="preparationPath" /></svg>
    <span class="flint-sr-only">{{ t('Page preparation') }}</span>
    <span>Go{{ report.table.engine ? ' + ' + report.table.engine : '' }}</span><b>{{ report.preparation }}</b>
  </section>
  <section v-else class="flint-list-inspector" data-flint-diagnostic data-position="footer" :aria-label="t('SQL Inspector details')">
    <div class="flint-sql-stats">
      <span v-if="!report.header">{{ t('Page preparation') }} <b>{{ report.preparation }}</b></span>
      <span class="flint-sql-time"><strong>SQL</strong> <b>{{ report.table.total }}</b></span>
      <span v-if="report.table.engine" :class="{ 'flint-sr-only': report.header }">{{ report.table.engine }}</span>
      <span>{{ report.table.count }}</span>
      <span>{{ report.table.counted }}</span>
      <button v-if="report.table.queries?.length" type="button" :aria-expanded="open" @click="open = !open">
        {{ t(open ? 'Hide queries' : 'Show queries') }}<Icon name="down" />
      </button>
    </div>
    <ol v-if="open">
      <li v-for="(query, index) in report.table.queries" :key="index">
        <div>
          <span>{{ query.label }}</span>
          <strong v-if="query.slow">{{ t('Slow query') }}</strong>
          <b>{{ query.duration }}</b>
        </div>
        <code>{{ query.pattern }}</code>
      </li>
    </ol>
  </section>
</template>
