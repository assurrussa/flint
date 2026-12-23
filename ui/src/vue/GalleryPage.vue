<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import type { GridLayout, GridSort } from '../datagrid/contract.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import type { ShellProps } from '../shared/contracts.ts'
import { gallerySlugControl, galleryStructuredFields, gallerySummary, type GallerySlug } from '../shared/gallery.ts'
import Rating from './Rating.vue'
import ChoicePicker from './ChoicePicker.vue'
import type { ChoiceValue } from '../shared/choiceSearch.ts'
import EditorField from './EditorField.vue'
import Icon from './Icon.vue'
import { confirmGalleryReset, galleryDraft, galleryGrid, galleryLayout, galleryNotification, saveGalleryLayout } from '../shared/gallery.ts'
import '../shared/gallery.css'
import '../shared/list.css'
import { useLocale } from './locale.ts'
import type { GalleryRoutes } from '../shared/galleryCommand.ts'
import { galleryGuide, exampleLanguages, feedbackExamples } from '../shared/galleryGuide.ts'
import { Alert, Badge, PageHeader, Panel, Tabs } from './primitives.ts'
import Select from './Select.vue'
import Tooltip from './Tooltip.vue'
import IconButton from './IconButton.vue'
import Checkbox from './Checkbox.vue'
import Input from './Input.vue'
import GalleryCommand from './GalleryCommand.vue'
import Button from './Button.vue'
import Drawer from './Drawer.vue'
import GallerySection from './GallerySection.vue'
import Shell from './Shell.vue'
import ComponentExamples from './ComponentExamples.vue'
import ShellExample from '../shared/examples/Shell.vue'
import HtmlEditor from './HtmlEditor.vue'
import RichTextField from './RichTextField.vue'

const props = defineProps<ShellProps & { galleryCommand?: GalleryRoutes, galleryGridKey?: string, gallerySlug?: GallerySlug, gallerySearch?: string, examplesOnly?: boolean }>()
const { t, locale } = useLocale()
const slug = ref(props.gallerySlug?.choices.title ?? '')
const showExamples = ref(false)
const selected = ref('Button')
const fullPage = ref(false)
function previewPage(open: boolean) {
  fullPage.value = open
  requestAnimationFrame(() => document.querySelector<HTMLElement>(
    open ? '.flint-heading button' : '.flint-examples select',
  )?.focus())
}
function followExample(event: MouseEvent) {
  if (event.target instanceof HTMLAnchorElement) showExamples.value = false
}
const generation = ref(0)
const rating = ref('3')
const chosen = ref<ChoiceValue>(['info'])
const remote = ref<ChoiceValue>([])
const summary = ref('')
const brandColor = ref('#1d56b5')
const metaPairs = ref<Record<string, string>>({ material: 'steel', finish: 'matte' })
const showLazyEditors = ref(false)
const notes = ref('## Desk Lamp\n\n- Matte finish\n- **LED** dimmer')
const snippet = ref('{\n  "currency": "USD",\n  "stock": 24\n}')
const structured = computed(() => galleryStructuredFields(t))
const strict = ref(false)
const counter = ref(true)
const tone = ref('info')
const badge = ref(true)
const options = computed(() => feedbackExamples(t))
const choices = computed(() => options.value.map(({ key, label }) => ({ value: key, label })))
const selectedTone = computed(() => options.value.find(option => option.key === tone.value) ?? options.value[0])
const validate = ref(false)
const examples = computed(() => galleryGuide(!!props.galleryCommand))
const quantity = ref(24)
const draft = ref(galleryDraft(t))
const sort = ref<GridSort>()
const display = ref('records')
const displayControl = ref<HTMLSelectElement>()
const drawer = ref(false)
const table = shallowRef(galleryLayout(props))
watch(() => [props.workspace, props.galleryGridKey], () => { table.value = galleryLayout(props, table.value) })
function setLayout(layout: GridLayout) {
  table.value = { ...table.value, layout, dirty: true }
}
const canPersist = computed(() => !!(props.workspace?.url && props.galleryGridKey))
const saving = ref(false)
async function saveLayout() {
  if (saving.value) return
  saving.value = true
  const submitted = table.value
  try {
    if (await saveGalleryLayout(submitted, t) && table.value === submitted) {
      table.value = galleryLayout(props, { ...submitted, dirty: false })
    }
  } finally { saving.value = false }
}
const grid = computed(() => galleryGrid(t, sort.value, quantity.value))
async function reset(event: MouseEvent) {
  if (!await confirmGalleryReset(t, event.currentTarget)) return
  generation.value++
  chosen.value = ['info']
  rating.value = '3'
  remote.value = []
  summary.value = ''
  brandColor.value = '#1d56b5'
  metaPairs.value = { material: 'steel', finish: 'matte' }
  showLazyEditors.value = false
  notes.value = '## Desk Lamp\n\n- Matte finish\n- **LED** dimmer'
  snippet.value = '{\n  "currency": "USD",\n  "stock": 24\n}'
  strict.value = false
  counter.value = true
  tone.value = 'info'
  badge.value = true
  validate.value = false
  draft.value = galleryDraft(t)
  slug.value = props.gallerySlug?.choices.title ?? ''
  quantity.value = 24
  sort.value = undefined
  table.value = { ...table.value, layout: {}, narrowMode: 'table', dirty: true }
  display.value = 'records'
  drawer.value = false
}
</script>

<template>
  <ShellExample v-if="fullPage" :shell="props" :on-back="() => previewPage(false)" />
  <Shell v-else v-bind="props" :title="t('Component gallery')">
    <PageHeader :title="t('Component gallery')" />
    <nav class="flint-example-nav" :aria-label="t('Component examples')" @click="followExample">
      <button type="button" class="flint-button flint-button-secondary" :aria-expanded="showExamples"
              @click="showExamples = !showExamples">
        {{ t('Component examples') }} <Icon name="chevron" />
      </button>
      <a href="#gallery-components">{{ t('Explore components') }}</a>
      <a v-for="item in examples" :key="item.target" :href="'#' + item.target">{{ t(item.title) }}</a>
      <a href="#gallery-code">{{ t('Code examples') }}</a>
    </nav>
    <ComponentExamples v-model="selected" @open-shell="previewPage(true)" />
    <div v-if="!examplesOnly" class="flint-gallery">
      <section class="flint-panel flint-section" aria-labelledby="gallery-controls">
        <h2 id="gallery-controls">{{ t('Controls') }}</h2>
        <p class="flint-field-hint">{{ t(canPersist ? 'Only the table layout can be saved.' : 'Changes to the examples stay on this page.') }}</p>
        <div class="flint-gallery-buttons">
          <Button @click="galleryNotification(t)">{{ t('Show notification') }}</Button>
          <Button variant="secondary" aria-haspopup="dialog" @click="reset">{{ t('Reset example') }}</Button>
          <Button disabled>{{ t('Disabled') }}</Button>
          <Checkbox v-model="validate">{{ t('Show validation') }}</Checkbox>
        </div>
        <div class="flint-gallery-fields">
          <div class="flint-field">
            <label for="gallery-product">{{ t('Product') }}</label>
            <Input id="gallery-product" v-model="draft.title" />
          </div>
          <div class="flint-field">
            <label for="gallery-sku">SKU</label>
            <Input id="gallery-sku" v-model="draft.sku" required :aria-invalid="validate && !draft.sku.trim()"
              :aria-describedby="validate && !draft.sku.trim() ? 'gallery-error' : undefined" />
            <p v-if="validate && !draft.sku.trim()" class="flint-field-error" id="gallery-error">{{ t('This field is required.') }}</p>
          </div>
        </div>
        <template v-if="gallerySlug">
          <p class="flint-field-hint">{{ t('Sample sources') }} · Desk Lamp · 1248 · LMP-84</p>
          <EditorField prefix="gallery-" :field="gallerySlug.field" :disabled="false"
                       :slug="gallerySlugControl(gallerySlug, slug, locale.language)" :read-only-file="false"
                       :model-value="slug" @update:model-value="slug = String($event ?? '')" />
        </template>
      </section>
      <section class="flint-gallery-table flint-list flint-panel flint-section" aria-labelledby="gallery-table">
        <h2 id="gallery-table">{{ t('Data table') }}</h2>
        <div class="flint-gallery-buttons">
          <label for="gallery-display">{{ t('Table state') }}</label>
          <select ref="displayControl" id="gallery-display" v-model="display">
            <option value="records">{{ t('Records') }}</option>
            <option value="empty">{{ t('Empty table') }}</option>
            <option value="loading">{{ t('Loading…') }}</option>
            <option value="error">{{ t('Server error') }}</option>
          </select>
          <Button v-if="canPersist" variant="secondary" :loading="saving" :disabled="!table.dirty" @click="saveLayout">{{ t('Save table layout') }}</Button>
          <Button variant="secondary" :disabled="display !== 'records'" aria-haspopup="dialog" @click="drawer = true">{{ t('View details') }}</Button>
        </div>
        <Drawer :open="drawer" :title="t('Product details')" @close="drawer = false">
          <p>{{ t('Desk lamp') }} · LT-002</p>
          <p>{{ t('In stock') }} · {{ quantity }}</p>
          <template #actions><Button @click="drawer = false">{{ t('Done') }}</Button></template>
        </Drawer>
        <div v-if="display === 'loading'" class="flint-gallery-loading" role="status" aria-busy="true">{{ t('Loading…') }}</div>
        <div v-else-if="display === 'error'" class="flint-alert flint-actions" role="alert">
          {{ t('Could not load the sample table.') }}
          <Button @click="display = 'records'; displayControl?.focus()">{{ t('Retry') }}</Button>
        </div>
        <DataGrid v-else v-bind="grid" :rows="display === 'empty' ? [] : grid.rows" :sort="sort" :on-sort="value => sort = value" :layout="table.layout" :on-layout-change="setLayout"
          :narrow-mode="table.narrowMode ?? 'table'" :on-narrow-mode-change="narrowMode => table = { ...table, narrowMode, dirty: true }"
          :resize-label="column => t('Resize {name}', { name: column.label })" :label="t('Data table')" :empty-label="t('No records found.')" />
      </section>
      <GalleryCommand v-if="galleryCommand" :key="generation" :routes="galleryCommand" :quantity="quantity" @apply="quantity = $event" />
      <GallerySection :key="'contact-' + generation" name="gallery-contact" :label="t('Contact details')" :initial="t('Reception')" />
      <GallerySection :key="'delivery-' + generation" name="gallery-delivery" :label="t('Delivery instructions')" :initial="t('Main entrance')" />
      <section class="flint-panel flint-section" aria-labelledby="gallery-html-title">
        <h2 id="gallery-html-title">HTML</h2>
        <HtmlEditor id="gallery-html" label="HTML" :value="draft.html" @change="draft.html = $event ?? ''" />
      </section>
      <section class="flint-panel flint-section" aria-labelledby="gallery-body-title">
        <h2 id="gallery-body-title">{{ t('Formatted text') }}</h2>
        <label class="flint-sr-only" id="gallery-body-label" for="gallery-body">{{ t('Formatted text') }}</label>
        <RichTextField id="gallery-body" :value="draft.body" :required="false" :disabled="false" @change="draft.body = $event" />
      </section>
      <Panel>
        <h2 id="gallery-tools">{{ t('Field options') }}</h2>
        <div :key="generation" class="flint-sample-fields">
          <div><label for="gallery-multi">{{ t('Search choices') }}</label>
            <ChoicePicker id="gallery-multi" v-model="chosen" :label="t('Search choices')" multiple :choices="choices" /></div>
          <div><label for="gallery-simple">{{ t('Simple list') }}</label>
            <ChoicePicker id="gallery-simple" v-model="chosen" :label="t('Simple list')" multiple list-only :choices="choices" /></div>
          <div v-if="gallerySearch"><label for="gallery-remote">{{ t('Server search by SKU') }}</label>
            <ChoicePicker id="gallery-remote" v-model="remote" :label="t('Server search by SKU')" multiple
                          :source="gallerySearch" placeholder="LT-002" /></div>
          <div>{{ t('Quality rating') }}<Rating :label="t('Quality rating')" :value="rating" confirm @change="rating = $event" /></div>
        </div>
        <EditorField :key="generation + '-' + strict" prefix="gallery-" :field="gallerySummary(t('Summary'), strict, counter)"
                     :model-value="summary" :disabled="false" :read-only-file="false"
                     @update:model-value="summary = String($event ?? '')" />
        <div class="flint-gallery-buttons">
          <Checkbox v-model="strict">{{ t('Strict limit') }}</Checkbox>
          <Checkbox v-model="counter">{{ t('Show counter') }}</Checkbox>
        </div>
        <div class="flint-sample-fields">
          <EditorField prefix="gallery-" :field="structured.color" :model-value="brandColor" :disabled="false" :read-only-file="false"
                       @update:model-value="brandColor = String($event ?? '')" />
          <EditorField prefix="gallery-" :field="structured.meta" :model-value="metaPairs" :disabled="false" :read-only-file="false"
                       @update:model-value="metaPairs = $event && typeof $event === 'object' && !Array.isArray($event) ? $event as Record<string, string> : {}" />
        </div>
        <div class="flint-gallery-buttons">
          <Checkbox v-model="showLazyEditors">{{ t('Show Markdown & Code editors') }}</Checkbox>
        </div>
        <div v-if="showLazyEditors" class="flint-sample-fields">
          <EditorField prefix="gallery-" :field="structured.markdown" :model-value="notes" :disabled="false" :read-only-file="false"
                       @update:model-value="notes = String($event ?? '')" />
          <EditorField prefix="gallery-" :field="structured.code" :model-value="snippet" :disabled="false" :read-only-file="false"
                       @update:model-value="snippet = String($event ?? '')" />
        </div>
        <div class="flint-gallery-buttons">
          <Select v-model="tone" :aria-label="t('Status')">
            <option v-for="item in options" :key="item.key" :value="item.key">{{ item.label }}</option>
          </Select>
          <Tooltip v-slot="{ id }" :text="t('Restore the initial status')">
            <IconButton icon="refresh" :label="t('Restore the initial status')" :aria-describedby="id" @click="tone = 'info'" />
          </Tooltip>
          <Checkbox v-model="badge">{{ t('Show a badge') }}</Checkbox>
        </div>
      </Panel>
      <Panel>
        <h2 id="gallery-feedback">{{ t('Status and feedback') }}</h2>
        <Tabs v-slot="{ item }" v-model="tone" :items="options" :label="t('Status and feedback')">
          <Alert :tone="selectedTone.key" role="status">
            <Badge v-if="badge" :tone="selectedTone.key">{{ item.label }}</Badge> {{ t('This is a sample notification.') }}
          </Alert>
        </Tabs>
      </Panel>
      <section class="flint-panel flint-section flint-example-code" aria-labelledby="gallery-code">
        <h2 id="gallery-code">{{ t('Code examples') }}</h2>
        <details v-for="example in examples" :key="example.target">
          <summary>{{ t(example.title) }}</summary>
          <div v-for="{ label, key } in exampleLanguages" :key="key">
            <strong>{{ label }}</strong><pre><code>{{ example[key] }}</code></pre>
          </div>
        </details>
      </section>
    </div>
  </Shell>
</template>
