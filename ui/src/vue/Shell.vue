<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3'
import { onMounted, onUnmounted, useTemplateRef, watch } from 'vue'

import { currentAppearance } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { closeNavigation, manageNavigation } from '../shared/navigation.ts'
import ModeSelect from './ModeSelect.vue'
import Navigation from './Navigation.vue'

const props = defineProps<ShellProps & { title: string, active?: string }>()
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const dialog = useTemplateRef<HTMLDialogElement>('dialog')

watch(() => props.appearance, currentAppearance.receive, { immediate: true })

let cleanup: (() => void) | undefined
onMounted(() => {
  if (dialog.value && trigger.value) cleanup = manageNavigation(dialog.value, trigger.value)
})
onUnmounted(() => cleanup?.())

function select(event: MouseEvent) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  closeNavigation(dialog.value, event.currentTarget instanceof Element && !event.currentTarget.hasAttribute('aria-current'))
}
</script>

<template>
  <div class="flint-layout">
    <Head :title="title" />
    <aside class="flint-sidebar">
      <div class="flint-brand-row"><Link class="flint-brand" href="/admin">Flint</Link></div>
      <Navigation :active="active" :navigation="navigation ?? []" :home-url="homeUrl ?? '/'" />
    </aside>
    <header class="flint-topbar">
      <div class="flint-topbar-inner">
        <button ref="trigger" class="flint-button flint-button-secondary flint-menu-trigger" type="button"
                aria-haspopup="dialog" @click="dialog?.showModal()">
          <span aria-hidden="true">☰</span><span class="flint-sr-only">Open navigation</span>
        </button>
        <span class="flint-topbar-title">{{ title }}</span>
        <ModeSelect v-if="appearance" label="Color mode" />
      </div>
    </header>
    <dialog ref="dialog" class="flint-menu" aria-label="Navigation">
      <div class="flint-brand-row">
        <span class="flint-brand">Flint</span>
        <button class="flint-menu-close" type="button" @click="closeNavigation(dialog)">Close navigation</button>
      </div>
      <Navigation :active="active" :navigation="navigation ?? []" :home-url="homeUrl ?? '/'" @select="select" />
    </dialog>
    <main class="flint-main"><slot /></main>
  </div>
</template>
