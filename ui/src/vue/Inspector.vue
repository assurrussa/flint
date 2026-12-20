<script lang="ts" setup>
import { computed } from 'vue'
import { inspectionView, type Inspection } from '../shared/inspector.ts'
import '../shared/inspector.css'
import { useLocale } from './locale.ts'

const props = defineProps<{ report: Inspection, position: 'header' | 'footer' }>()
const { locale, t } = useLocale()
const view = computed(() => inspectionView(props.report, props.position, locale.value.language, t))
</script>

<template>
  <section class="flint-inspector" :aria-label="t(position === 'header' ? 'SQL Inspector overview' : 'SQL Inspector details')" data-flint-diagnostic :data-position="position">
    <div class="flint-inspector-line">
      <strong>{{ t('SQL Inspector') }}</strong>
      <span v-if="position === 'header' || !report.header">{{ t('Page preparation') }} <b>{{ view.preparation }}</b></span>
    </div>
    <div v-for="(table, index) in view.tables" :key="index" class="flint-inspector-table">
      <div class="flint-inspector-line">
        <small>{{ table.key }}</small>
        <b v-if="table.engine">{{ table.engine }}</b>
        <span v-if="table.total">SQL <b>{{ table.total }}</b></span>
        <span v-if="table.count">{{ table.count }}</span>
        <span v-if="table.counted">{{ table.counted }}</span>
      </div>
      <details v-for="(q, i) in table.queries" :key="i">
        <summary><span class="flint-inspector-action">
          <span>{{ q.label }}</span>
          <strong v-if="q.slow">{{ t('Slow query') }}</strong>
          <b>{{ q.duration }}</b>
        </span></summary>
        <code>{{ q.pattern }}</code>
      </details>
    </div>
  </section>
</template>
