<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3'
import { computed, onMounted, onUnmounted, ref, useId, useTemplateRef, watch } from 'vue'
import type { SlotProps } from '../shared/contracts.ts'
import { backdropClick, keyboardModifiesClick, manageDialog, searchShortcut } from '../shared/navigation.ts'
import { paletteLifecycle, rememberRecord, searchOptions, selectedResultIndex, shortcutHelp, workspaceShortcut, type RecordResult } from '../shared/recordNavigation.ts'
import { searchKey } from '../shared/search.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const page = usePage()
const records = ref<RecordResult[]>([])
const failed = ref(false)
const help = useTemplateRef<HTMLDetailsElement>('help')
watch(() => [page.props, props.workspace], () => {
  const { resource, record, mode } = page.props as { resource?: { key: string }, record?: { id: string }, mode?: string }
  if (mode === 'edit' && resource && record) void rememberRecord(props, resource.key, record.id)
}, { immediate: true })
const query = ref('')
const selection = ref<string>()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const input = useTemplateRef<HTMLInputElement>('input')
const id = useId()
watch([input, dialog, () => props.recordNavigation, () => props.workspace], (_, __, onCleanup) => {
  if (!input.value || !dialog.value) return
  onCleanup(paletteLifecycle(props, dialog.value, input.value, (results, error) => {
    records.value = results
    failed.value = !!error
  }))
}, { flush: 'post' })
const items = computed(() => searchOptions(props, locale.value.language, query.value, records.value))
const selected = computed(() => selectedResultIndex(items.value, selection.value))

function open(showHelp = false) {
  if (!dialog.value || dialog.value.open) return
  if (help.value) help.value.open = showHelp
  if (input.value) input.value.value = ''
  query.value = ''
  selection.value = undefined
  dialog.value.showModal()
  dialog.value.dispatchEvent(new Event('flint:open'))
  input.value?.focus()
}

function shortcut(event: KeyboardEvent) {
  if (props.recordNavigation) workspaceShortcut(event, () => open(true))
  if (!searchShortcut(event)) return
  event.preventDefault()
  open()
}

function keys(event: KeyboardEvent) {
  searchKey(event, items.value.length, selected.value, index => { selection.value = items.value[index]?.url }, index => {
    dialog.value?.close()
    const item = items.value[index]
    if (item) router.visit(item.url)
  })
}

let restore: (() => void) | undefined
onMounted(() => {
  if (dialog.value && trigger.value) restore = manageDialog(dialog.value, trigger.value)
  window.addEventListener('keydown', shortcut)
})
onUnmounted(() => {
  restore?.()
  window.removeEventListener('keydown', shortcut)
})
watch(selected, index => {
  if (dialog.value?.open) document.getElementById(id + '-' + index)?.scrollIntoView({ block: 'nearest' })
}, { flush: 'post' })
</script>

<template>
  <button ref="trigger" type="button" class="flint-icon-button flint-search-trigger"
          aria-haspopup="dialog" aria-keyshortcuts="Control+K Meta+K"
          :aria-label="t('Search administration')" :title="t('Search administration')" @click="open()">
    <Icon name="search" /><span>{{ t('Search administration') }}</span><kbd>⌘/Ctrl K</kbd>
  </button>
  <dialog ref="dialog" class="flint-search" :aria-label="t('Search administration')"
          @click="backdropClick($event) && dialog?.close()">
    <section>
      <div class="flint-field flint-search-field">
        <Icon name="search" />
        <input ref="input" v-model="query" role="combobox" :aria-label="t('Search pages')" :placeholder="t(recordNavigation ? 'Search pages and records' : 'Search pages')"
               :aria-controls="id" aria-expanded="true" aria-autocomplete="list"
               :aria-activedescendant="items.length ? id + '-' + selected : undefined"
               @input="selection = undefined" @keydown="keys">
        <button class="flint-icon-button" :aria-label="t('Close search')" type="button" @click="dialog?.close()">
          <Icon name="close" />
        </button>
      </div>
      <ul :id="id" class="flint-search-items" role="listbox" :aria-label="t('Search pages')">
        <li v-for="(item, index) in items" :key="item.id ?? item.url" role="presentation">
          <span v-if="item.heading" class="flint-search-heading">{{ item.heading }}</span>
          <Link :id="id + '-' + index" role="option" tabindex="-1" :aria-selected="index === selected" :href="item.url"
                @mousemove="selection = item.url" @click="!keyboardModifiesClick($event) && dialog?.close()">
            <span>{{ item.title }}</span><small>{{ item.detail }}</small>
          </Link>
        </li>
      </ul>
      <p v-if="failed" class="flint-empty" role="status">{{ t('Record search unavailable.') }}</p>
      <p v-else-if="!items.length" class="flint-empty" role="status">{{ t('No matching pages.') }}</p>
      <details v-if="recordNavigation" class="flint-search-help" ref="help">
        <summary>{{ t('Keyboard shortcuts') }}</summary>
        <div v-for="[key, label] in shortcutHelp(t)" :key="key"><span>{{ label }}</span><kbd>{{ key }}</kbd></div>
      </details>
    </section>
  </dialog>
</template>
