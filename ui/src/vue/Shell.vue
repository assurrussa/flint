<script setup lang="ts">
import { Head } from '@inertiajs/vue3'
import { computed, ref, useTemplateRef, watch } from 'vue'

import { currentAppearance } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import { backdropClick, closeNavigation, desktopQuery, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
import Brand from './Brand.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import ShellSlots from './ShellSlots.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<ShellProps & { title: string, active?: string }>()
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const closed = ref(sidebarClosed())
const drawerOpen = ref(false)
const configured = computed(() => props.slots ?? {})
const hasSidebar = computed(() => !!configured.value.sidebar?.length)
const { t } = useLocale()
const triggerLabel = computed(() => t(closed.value ? 'Open navigation' : 'Close navigation'))

watch(() => props.appearance, currentAppearance.receive, { immediate: true })
watch(() => [props.locale, props.localeRevision], () => currentLocale.receive(props), { immediate: true })
watch([dialog, trigger], ([menu, button], _, cleanup) => {
  if (!menu || !button) return
  const restore = manageNavigation(menu, button)
  const onClose = () => { drawerOpen.value = false }
  menu.addEventListener('close', onClose)
  cleanup(() => {
    menu.removeEventListener('close', onClose)
    restore()
  })
}, { flush: 'post' })

function toggle() {
  if (!window.matchMedia(desktopQuery).matches) {
    dialog.value?.showModal()
    dialog.value?.querySelector<HTMLButtonElement>('.flint-menu-close')?.focus()
    drawerOpen.value = true
    return
  }
  closed.value = !closed.value
  saveSidebar(closed.value)
}

function select(event: MouseEvent) {
  if (!keyboardModifiesClick(event)) closeNavigation(dialog.value, true)
}
</script>

<template>
  <div class="flint-layout" :data-sidebar="hasSidebar && !closed ? 'open' : 'closed'">
    <Head :title="title" />
    <aside v-if="hasSidebar" id="flint-sidebar" class="flint-sidebar">
      <Brand />
      <ShellSlots :entries="configured.sidebar" :props="props" />
      <div class="flint-sidebar-footer"><ShellSlots :entries="configured.footer" :props="props" /></div>
    </aside>
    <header class="flint-topbar">
      <div class="flint-topbar-inner">
        <template v-if="hasSidebar">
          <button class="flint-icon-button flint-sidebar-trigger" type="button" :aria-label="triggerLabel"
                  :title="triggerLabel" aria-controls="flint-sidebar" :aria-expanded="!closed" @click="toggle">
            <Icon name="sidebar" />
          </button>
          <button ref="trigger" class="flint-icon-button flint-menu-trigger" type="button"
                  aria-haspopup="dialog" aria-controls="flint-navigation-dialog" :aria-expanded="drawerOpen"
                  :aria-label="t('Open navigation')" :title="t('Open navigation')" @click="toggle">
            <Icon name="menu" />
          </button>
        </template>
        <span class="flint-topbar-title">{{ title }}</span>
        <div class="flint-header-actions"><ShellSlots :entries="configured.header" :props="props" /></div>
      </div>
    </header>
    <dialog v-if="hasSidebar" id="flint-navigation-dialog" ref="dialog" class="flint-menu" :aria-label="t('Navigation')"
            @click="backdropClick($event) && closeNavigation(dialog)">
      <div class="flint-menu-body">
        <Brand :on-close="() => closeNavigation(dialog)" />
        <ShellSlots :entries="configured.sidebar" :props="{ ...props, onNavigate: select }" />
        <div class="flint-sidebar-footer"><ShellSlots :entries="configured.footer" :props="props" /></div>
      </div>
    </dialog>
    <main class="flint-main">
      <ShellSlots :entries="configured.breadcrumbs" :props="props" />
      <slot />
    </main>
    <footer v-if="configured.footer?.length" class="flint-panel-footer">
      <ShellSlots :entries="configured.footer" :props="props" />
    </footer>
  </div>
</template>
