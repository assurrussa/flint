<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  computeBarRects, computeChartGeometry, defaultChartValueFormat,
  type ChartPeriodOption, type ChartSeries, type ChartType,
} from '../shared/chart.ts'
import '../shared/chart.css'

const props = withDefaults(defineProps<{
  type?: ChartType
  series: readonly ChartSeries[]
  title?: string
  yLabel?: string
  height?: number
  stacked?: boolean
  showLegend?: boolean
  showGrid?: boolean
  periods?: readonly ChartPeriodOption[]
  activePeriod?: string
  formatValue?: (value: number) => string
  emptyLabel?: string
}>(), {
  type: 'line',
  height: 220,
  stacked: false,
  showLegend: true,
  showGrid: true,
  emptyLabel: 'No data yet.',
})

const emit = defineEmits<{ periodChange: [period: string] }>()

const hidden = ref<string[]>([])
const activeIndex = ref<number | null>(null)
const fmt = computed(() => props.formatValue ?? defaultChartValueFormat)
const geo = computed(() =>
  computeChartGeometry(props.series, new Set(hidden.value), {
    height: props.height,
    stacked: props.type === 'bar' && props.stacked,
    formatValue: fmt.value,
  }),
)
const visibleSeries = computed(() => geo.value.series.filter(s => !s.hidden))
const barLayout = computed(() => computeBarRects(geo.value, visibleSeries.value, props.stacked))
const hasData = computed(() => geo.value.categories.length > 0 && props.series.length > 0)
const activeCategory = computed(() => activeIndex.value !== null ? geo.value.categories[activeIndex.value] : undefined)

function toggleSeries(key: string) {
  hidden.value = hidden.value.includes(key) ? hidden.value.filter(k => k !== key) : [...hidden.value, key]
}

function selectPeriod(value: string) {
  emit('periodChange', value)
}

function onStageBlur(event: FocusEvent) {
  const stage = event.currentTarget as HTMLElement | null
  if (!stage?.contains(event.relatedTarget as Node | null)) activeIndex.value = null
}
</script>

<template>
  <div class="flint-chart" :data-chart-type="type">
    <div v-if="title || (periods && periods.length > 0)" class="flint-chart-header">
      <h3 v-if="title" class="flint-chart-title">{{ title }}</h3>
      <div v-if="periods && periods.length > 0" class="flint-chart-periods" role="group" :aria-label="title ?? 'Period'">
        <button v-for="period in periods" :key="period.value" type="button" class="flint-chart-period"
                :aria-pressed="activePeriod === period.value" @click="selectPeriod(period.value)">
          {{ period.label }}
        </button>
      </div>
    </div>

    <p v-if="!hasData" class="flint-chart-empty">{{ emptyLabel }}</p>

    <div v-else-if="type === 'donut'" class="flint-chart-donut-wrap">
      <svg class="flint-chart-donut-svg" viewBox="0 0 200 200" role="img" :aria-label="title ?? 'Donut chart'">
        <path v-for="(slice, idx) in geo.donutSlices" :key="slice.key" :d="slice.path" :fill="slice.color"
              tabindex="0" class="flint-chart-bar"
              :aria-label="`${slice.label}: ${fmt(slice.value)} (${slice.percentage}%)`"
              @mouseenter="activeIndex = idx" @focus="activeIndex = idx"
              @mouseleave="activeIndex = null" @blur="activeIndex = null" />
        <text x="100" y="96" text-anchor="middle" class="flint-chart-donut-total">{{ fmt(geo.donutTotal) }}</text>
        <text x="100" y="114" text-anchor="middle" class="flint-chart-donut-sub">
          {{ activeIndex !== null && geo.donutSlices[activeIndex] ? `${geo.donutSlices[activeIndex]!.percentage}%` : 'Total' }}
        </text>
      </svg>
      <div v-if="showLegend" class="flint-chart-legend">
        <span v-for="slice in geo.donutSlices" :key="slice.key" class="flint-chart-tooltip-item">
          <span class="flint-chart-swatch" :style="{ background: slice.color }" />
          <span>{{ slice.label }}</span>
          <strong>{{ fmt(slice.value) }}</strong>
        </span>
      </div>
    </div>

    <div v-else class="flint-chart-stage" @mouseleave="activeIndex = null" @focusout="onStageBlur">
      <svg class="flint-chart-svg" :viewBox="`0 0 ${geo.width} ${geo.height}`" role="img" :aria-label="title ?? 'Chart'">
        <text v-if="yLabel" :x="geo.plotLeft" y="10" class="flint-chart-axis-label">{{ yLabel }}</text>
        <g v-for="tick in geo.ticks" :key="tick.y">
          <line v-if="showGrid" :x1="geo.plotLeft" :y1="tick.y" :x2="geo.plotLeft + geo.plotWidth" :y2="tick.y" class="flint-chart-gridline" />
          <text :x="geo.plotLeft - 8" :y="tick.y + 4" text-anchor="end" class="flint-chart-axis-label">{{ tick.label }}</text>
        </g>

        <template v-if="type === 'bar'">
          <rect v-for="bar in barLayout.bars" :key="bar.key"
                :x="bar.x" :y="bar.y" :width="bar.width" :height="bar.height"
                rx="3" :fill="bar.color" tabindex="0" class="flint-chart-bar"
                :aria-label="`${bar.seriesLabel} ${bar.category}: ${fmt(bar.value)}`"
                @mouseenter="activeIndex = bar.catIdx" @focus="activeIndex = bar.catIdx" />
          <text v-for="(cat, catIdx) in geo.categories" :key="cat"
                :x="barLayout.labelCenters[catIdx]" :y="geo.height - 10"
                text-anchor="middle" class="flint-chart-axis-label">{{ cat }}</text>
        </template>

        <template v-else>
          <g v-for="s in visibleSeries" :key="s.key">
            <path v-if="type === 'area' && s.areaPath" :d="s.areaPath" :fill="s.color" opacity="0.14" />
            <polyline :points="s.polyline" fill="none" :stroke="s.color" stroke-width="2.25"
                      stroke-linecap="round" stroke-linejoin="round" />
            <circle v-for="(pt, idx) in s.points" :key="pt.label" :cx="pt.x" :cy="pt.y"
                    :r="activeIndex === idx ? 5 : 3.25" :fill="s.color" tabindex="0" class="flint-chart-point"
                    :aria-label="`${s.label} ${pt.label}: ${fmt(pt.value)}`"
                    @mouseenter="activeIndex = idx" @focus="activeIndex = idx" />
          </g>
          <template v-for="(cat, idx) in geo.categories" :key="cat">
            <text v-if="geo.series[0]?.points[idx]" :x="geo.series[0]!.points[idx]!.x" :y="geo.height - 10"
                  text-anchor="middle" class="flint-chart-axis-label">{{ cat }}</text>
          </template>
        </template>
      </svg>

      <div v-if="activeCategory !== undefined && activeIndex !== null" class="flint-chart-tooltip" role="status" aria-live="polite">
        <strong>{{ activeCategory }}</strong>
        <template v-for="s in visibleSeries" :key="s.key">
          <span v-if="s.points[activeIndex]" class="flint-chart-tooltip-item">
            <span class="flint-chart-swatch" :style="{ background: s.color }" />
            <span>{{ s.label }}:</span>
            <strong>{{ fmt(s.points[activeIndex]!.value) }}</strong>
          </span>
        </template>
      </div>
    </div>

    <div v-if="hasData && showLegend && type !== 'donut' && geo.series.length > 0" class="flint-chart-legend">
      <button v-for="s in geo.series" :key="s.key" type="button" class="flint-chart-legend-item"
              :aria-pressed="!s.hidden" @click="toggleSeries(s.key)">
        <span class="flint-chart-swatch" :style="{ background: s.color }" />
        <span>{{ s.label }}</span>
      </button>
    </div>
  </div>
</template>
