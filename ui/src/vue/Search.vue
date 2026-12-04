<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, onMounted, onUnmounted, ref, useId, useTemplateRef, watch } from 'vue'
import type { SlotProps } from '../shared/contracts.ts'
import { backdropClick, keyboardModifiesClick, manageDialog, searchShortcut } from '../shared/navigation.ts'
import { filterLinks, searchKey } from '../shared/search.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const query = ref('')
const selection = ref(0)
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const input = useTemplateRef<HTMLInputElement>('input')
const id = useId()
const items = computed(() => filterLinks(props.searchItems ?? [], locale.value.language, query.value))
const selected = computed(() => Math.min(selection.value, Math.max(items.value.length - 1, 0)))

function open() {
  if (!dialog.value || dialog.value.open) return
  query.value = ''
  selection.value = 0
  dialog.value.showModal()
  input.value?.focus()
}

function shortcut(event: KeyboardEvent) {
  if (!searchShortcut(event)) return
  event.preventDefault()
  open()
}

function keys(event: KeyboardEvent) {
  searchKey(event, items.value.length, selected.value, index => { selection.value = index }, index => {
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
          :aria-label="t('Search administration')" :title="t('Search administration')" @click="open">
    <Icon name="search" /><span>{{ t('Search administration') }}</span><kbd>⌘/Ctrl K</kbd>
  </button>
  <dialog ref="dialog" class="flint-search" :aria-label="t('Search administration')"
          @click="backdropClick($event) && dialog?.close()">
    <section>
      <div class="flint-field flint-search-field">
        <Icon name="search" />
        <input ref="input" v-model="query" role="combobox" :aria-label="t('Search pages')" :placeholder="t('Search pages')"
               :aria-controls="id" aria-expanded="true" aria-autocomplete="list"
               :aria-activedescendant="items.length ? id + '-' + selected : undefined"
               @input="selection = 0" @keydown="keys">
        <button class="flint-icon-button" :aria-label="t('Close search')" type="button" @click="dialog?.close()">
          <Icon name="close" />
        </button>
      </div>
      <ul :id="id" class="flint-search-items" role="listbox" :aria-label="t('Search pages')">
        <li v-for="(item, index) in items" :key="item.id ?? item.url" role="presentation">
          <Link :id="id + '-' + index" role="option" tabindex="-1" :aria-selected="index === selected" :href="item.url"
                @mouseenter="selection = index" @click="!keyboardModifiesClick($event) && dialog?.close()">
            <span>{{ item.title }}</span><small>{{ item.url }}</small>
          </Link>
        </li>
      </ul>
      <p v-if="!items.length" class="flint-empty" role="status">{{ t('No matching pages.') }}</p>
    </section>
  </dialog>
</template>
