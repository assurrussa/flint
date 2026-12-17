<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, nextTick, onMounted, ref, shallowRef, toRaw, useTemplateRef, type Component } from 'vue'
import registry from 'virtual:flint-slots'
import type { ShellProps } from '../shared/contracts.ts'
import {
  arrange, chartLine, dashboardLayout, dashboardSnapshot, defaultLayout, focusMovedWidget, focusWidgetResult,
  handleEditorKey, maxValue, moveWidget, receiveDashboard, resizeWidget, saveDashboardLayout, selectedWidth,
  showWidget, widgetEmptyText, widgetPosition, widgetWidths, type Widget,
} from '../shared/dashboard.ts'
import { localized, localizedError } from '../shared/locale.ts'
import { workspaceErrorCode } from '../shared/workspace.ts'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'
import '../shared/dashboard.css'

const props = defineProps<{ widgets: Widget[], shell: ShellProps }>()
const customWidgets = registry as Record<string, Component | undefined>
const { locale, t } = useLocale()
// A widget key can be a Vue proxy property such as "hasOwnProperty".
// Read the plain server payload before looking up width overrides.
const page = dashboardSnapshot({ workspace: toRaw(props.shell.workspace) })
const layout = shallowRef(dashboardLayout(page, props.widgets))
onMounted(() => receiveDashboard(page))
const widths = computed(() => props.shell.workspace?.dashboardWidths)
const showWidths = ref(false)
const busy = ref(false)
const error = ref('')
const editor = useTemplateRef<HTMLDetailsElement>('editor')
const movedKey = ref('')
const arranged = computed(() => arrange(props.widgets, layout.value))
const visible = computed(() => arranged.value.filter(widget => !layout.value.hidden.includes(widget.key)))
const title = (widget: Widget) => localized(locale.value.language, widget.title, widget.titles)
function move(event: Event, key: string, delta: -1 | 1) {
  if (busy.value) return
  const next = moveWidget(layout.value, key, delta)
  if (next === layout.value) return
  const button = event.currentTarget as HTMLButtonElement
  movedKey.value = key
  layout.value = next
  void nextTick(() => focusMovedWidget(button))
}
function reset() {
  if (busy.value) return
  movedKey.value = ''
  layout.value = defaultLayout(props.widgets)
}
// Restore before closing. Rapid reopen can coalesce the native toggle events.
function restoreOnClose() {
  movedKey.value = ''
  showWidths.value = false
  if (!widths.value || !editor.value?.open) return
  layout.value = dashboardLayout(page, props.widgets)
  error.value = ''
}
function close() {
  restoreOnClose()
  if (editor.value) editor.value.open = false
  focusWidgetResult(editor.value, 'summary')
}
async function save() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await saveDashboardLayout(page, props.widgets, layout.value)
    close()
  } catch (err) {
    error.value = workspaceErrorCode(err)
    void nextTick(() => focusWidgetResult(editor.value, '[role="alert"]'))
  } finally { busy.value = false }
}
</script>

<template>
  <details v-if="shell.workspace?.url" class="flint-widget-editor" ref="editor" :data-widths="widths" :data-show-widths="showWidths"
           @keydown="handleEditorKey($event, busy, close)">
    <summary class="flint-button" :aria-disabled="busy"
             @click="busy ? $event.preventDefault() : restoreOnClose()">
      <Icon name="grid" /><span>{{ t('Arrange widgets') }}</span>
    </summary>
    <button v-if="widths" type="button" class="flint-widget-width-toggle flint-button flint-button-secondary"
            :aria-expanded="showWidths" :disabled="busy" @click="showWidths = !showWidths">
      {{ t('Desktop widths') }}<Icon name="chevron" />
    </button>
    <p v-if="widths" class="flint-widget-hint">{{ t('Widths apply on wide screens.') }}</p>
    <div class="flint-widget-rows">
      <div v-for="(widget, index) in arranged" :key="widget.key" class="flint-widget-row">
        <label><input type="checkbox" :checked="!layout.hidden.includes(widget.key)" :disabled="busy"
                      @change="!busy && (layout = showWidget(layout, widget.key))" /> {{ title(widget) }}</label>
        <select v-if="widths" :aria-label="t('Width') + ' · ' + title(widget)" :disabled="busy"
                :value="selectedWidth(layout, widget.key) ?? ''"
                @change="!busy && (layout = resizeWidget(layout, widget.key, ($event.currentTarget as HTMLSelectElement).value))">
          <option value="">{{ t('Auto ({span}/12)', { span: widget.span }) }}</option>
          <option v-for="span in widgetWidths" :key="span" :value="span">{{ span }} / 12</option>
        </select>
        <button type="button" class="flint-icon-button" :disabled="busy || index === 0"
                :aria-label="t('Move up') + ' · ' + title(widget)" @click="move($event, widget.key, -1)">↑</button>
        <button type="button" class="flint-icon-button" :disabled="busy || index + 1 === arranged.length"
                :aria-label="t('Move down') + ' · ' + title(widget)" @click="move($event, widget.key, 1)">↓</button>
      </div>
    </div>
    <span class="flint-sr-only" role="status">{{ widgetPosition(arranged, movedKey, locale.language) }}</span>
    <p v-if="error" role="alert" tabindex="-1">{{ localizedError(locale.language, '', error) }}</p>
    <div class="flint-widget-controls">
      <button type="button" :disabled="busy" class="flint-button flint-button-secondary"
              @click="reset">{{ t('Reset widgets') }}</button>
      <button v-if="widths" type="button" :disabled="busy" class="flint-button flint-button-secondary"
              @click="!busy && close()">{{ t('Cancel') }}</button>
      <button type="button" :disabled="busy" class="flint-button" @click="save">{{ t('Save') }}</button>
    </div>
  </details>
  <div class="flint-widgets">
    <section v-for="widget in visible" :key="widget.key" class="flint-panel flint-widget" :data-kind="widget.kind"
             :aria-label="title(widget)" :style="{ '--widget-span': selectedWidth(layout, widget.key) ?? widget.span }">
      <h2>{{ title(widget) }}</h2>
      <p v-if="widget.failed" role="status">{{ t('Unable to load widget.') }}</p>
      <template v-else-if="widget.kind === 'custom'">
        <component :is="widget.component ? customWidgets[widget.component] : undefined"
                   v-if="widget.component && customWidgets[widget.component] && (widget.data !== undefined || !widget.emptyState)"
                   v-bind="shell" :widget="widget" :data="widget.data" />
        <p v-else class="flint-widget-empty">{{ widgetEmptyText(widget, locale.language) }}</p>
      </template>
      <template v-else>
        <strong v-if="widget.value">{{ widget.value }}</strong>
        <svg v-if="widget.kind === 'chart' && widget.items?.length" viewBox="0 0 200 50" preserveAspectRatio="none" aria-hidden="true">
          <polyline :points="chartLine(widget)" stroke="currentColor" fill="none" stroke-width="2" vector-effect="non-scaling-stroke" />
        </svg>
        <ul v-if="widget.items?.length">
          <li v-for="(item, i) in widget.items" :key="i">
            <Link v-if="item.url" :href="item.url" :class="widget.kind === 'actions' ? 'flint-button flint-button-secondary' : ''">
              <Icon v-if="widget.kind === 'actions'" name="chevron" /><span>{{ localized(locale.language, item.label, item.labels) }}</span>
            </Link>
            <span v-else>{{ localized(locale.language, item.label, item.labels) }}</span>
            <progress v-if="widget.kind === 'distribution'" :aria-label="localized(locale.language, item.label, item.labels)"
                      :value="item.value" :max="maxValue(widget)" />
            <small>{{ item.detail || (['chart', 'distribution', 'monitor'].includes(widget.kind) ? item.value : '') }}</small>
          </li>
        </ul>
        <p v-else-if="!widget.value" class="flint-widget-empty">{{ widgetEmptyText(widget, locale.language) }}</p>
      </template>
    </section>
  </div>
</template>
