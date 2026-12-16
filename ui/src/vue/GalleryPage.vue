<script setup lang="ts">
import { computed, ref } from 'vue'
import type { GridLayout, GridSort } from '../datagrid/contract.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import type { ShellProps } from '../shared/contracts.ts'
import { confirmGalleryReset, galleryDraft, galleryGrid, galleryNotification } from '../shared/gallery.ts'
import '../shared/gallery.css'
import '../shared/list.css'
import { useLocale } from './locale.ts'
import type { GalleryRoutes } from '../shared/galleryCommand.ts'
import GalleryCommand from './GalleryCommand.vue'
import GallerySection from './GallerySection.vue'
import Shell from './Shell.vue'
import HtmlEditor from './HtmlEditor.vue'
import RichTextField from './RichTextField.vue'

const props = defineProps<ShellProps & { galleryCommand?: GalleryRoutes }>()
const { t } = useLocale()
const generation = ref(0)
const quantity = ref(24)
const draft = ref(galleryDraft(t))
const sort = ref<GridSort>()
const layout = ref<GridLayout>({})
const grid = computed(() => galleryGrid(t, sort.value, quantity.value))
async function reset(event: MouseEvent) {
  if (!await confirmGalleryReset(t, event.currentTarget)) return
  generation.value++
  draft.value = galleryDraft(t)
  quantity.value = 24
  sort.value = undefined
  layout.value = {}
}
</script>

<template>
  <Shell v-bind="props" :title="t('Component gallery')">
    <header class="flint-heading"><h1>{{ t('Component gallery') }}</h1></header>
    <div class="flint-gallery">
      <section class="flint-panel flint-section">
        <h2>{{ t('Controls') }}</h2>
        <p class="flint-field-hint">{{ t('Changes to the examples stay on this page.') }}</p>
        <div class="flint-gallery-buttons">
          <button type="button" class="flint-button" @click="galleryNotification(t)">{{ t('Show notification') }}</button>
          <button type="button" class="flint-button flint-button-secondary" @click="reset">{{ t('Reset example') }}</button>
          <button type="button" class="flint-button" disabled>{{ t('Disabled') }}</button>
        </div>
        <div class="flint-field">
          <label for="gallery-product">{{ t('Product') }}</label>
          <input id="gallery-product" v-model="draft.title" />
        </div>
        <div class="flint-field">
          <label for="gallery-sku">SKU</label>
          <input id="gallery-sku" readonly aria-invalid="true" aria-describedby="gallery-error" value="" />
          <p class="flint-field-error" id="gallery-error">{{ t('This field is required.') }}</p>
        </div>
      </section>
      <section class="flint-gallery-table flint-list flint-panel flint-section">
        <h2>{{ t('Data table') }}</h2>
        <DataGrid v-bind="grid" :sort="sort" :on-sort="value => sort = value" :layout="layout" :on-layout-change="value => layout = value"
          :resize-label="column => t('Resize {name}', { name: column.label })" :label="t('Data table')" :empty-label="t('No records found.')" />
      </section>
      <section class="flint-panel flint-section">
        <h2>HTML</h2>
        <HtmlEditor id="gallery-html" label="HTML" :value="draft.html" @change="draft.html = $event ?? ''" />
      </section>
      <section class="flint-panel flint-section">
        <h2>{{ t('Formatted text') }}</h2>
        <label class="flint-sr-only" id="gallery-body-label" for="gallery-body">{{ t('Formatted text') }}</label>
        <RichTextField id="gallery-body" :value="draft.body" :required="false" :disabled="false" @change="draft.body = $event" />
      </section>
      <GallerySection :key="'contact-' + generation" name="gallery-contact" :label="t('Contact details')" :initial="t('Reception')" />
      <GallerySection :key="'delivery-' + generation" name="gallery-delivery" :label="t('Delivery instructions')" :initial="t('Main entrance')" />
      <GalleryCommand v-if="galleryCommand" :key="generation" :routes="galleryCommand" @apply="quantity = $event" />
    </div>
  </Shell>
</template>
