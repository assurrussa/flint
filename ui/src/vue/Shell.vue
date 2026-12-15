<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3'
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'

import { receiveDisplay } from '../shared/display.ts'
import { currentAppearance } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import { backdropClick, closeNavigation, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
import { operationSummary, watchOperationCenter, type OperationCenter } from '../shared/operations.ts'
import '../shared/operations.css'
import Brand from './Brand.vue'
import Icon from './Icon.vue'
import NotificationBell from './NotificationBell.vue'
import { useLocale } from './locale.ts'
import ShellSlots from './ShellSlots.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<ShellProps & { title: string, active?: string, operationsSummary?: OperationCenter }>()
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const closed = ref(sidebarClosed())
const drawerOpen = ref(false)
const configured = computed(() => props.slots ?? {})
const hasSidebar = computed(() => !!configured.value.sidebar?.length)
const { t, locale } = useLocale()
const watched = shallowRef<OperationCenter>()
const center = computed(() => props.operationsSummary ?? watched.value)
const hint = computed(() => center.value && operationSummary(center.value, locale.value.language))
watch(() => props.operationCenter, (value, _, cleanup) => {
  watched.value = value
  if (value && !props.operationsSummary) cleanup(watchOperationCenter(value, next => { watched.value = next }))
}, { immediate: true })
const sidebarState = computed(() => hasSidebar.value ? closed.value ? 'compact' : 'open' : 'none')

watch(() => props.workspace, () => receiveDisplay(props), { immediate: true })
watch(() => props.appearance, currentAppearance.receive, { immediate: true })
watch(() => [props.locale, props.localeRevision, props.feedbackMessages], () => currentLocale.receive(props), { immediate: true })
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

function toggleSidebar() {
  closed.value = !closed.value
  saveSidebar(closed.value)
}

function openDrawer() {
  dialog.value?.showModal()
  dialog.value?.querySelector<HTMLButtonElement>('.flint-menu-close')?.focus()
  drawerOpen.value = true
}

function select(event: MouseEvent) {
  if (!keyboardModifiesClick(event)) closeNavigation(dialog.value, true)
}
</script>

<template>
  <div class="flint-layout" :data-sidebar="sidebarState">
    <Head :title="title" />
    <aside v-if="hasSidebar" id="flint-sidebar" class="flint-sidebar">
      <Brand :brand="brand" :href="dashboardUrl" :expanded="!closed" :on-toggle="toggleSidebar" />
      <ShellSlots :entries="configured.sidebar" :props="{ ...props, sidebarCollapsed: closed }" />
      <div class="flint-sidebar-footer"><ShellSlots :entries="configured.footer" :props="props" /></div>
    </aside>
    <header class="flint-topbar">
      <div class="flint-topbar-inner">
        <button v-if="hasSidebar" ref="trigger" class="flint-icon-button flint-menu-trigger" type="button"
                aria-haspopup="dialog" aria-controls="flint-navigation-dialog" :aria-expanded="drawerOpen"
                :aria-label="t('Open navigation')" :title="t('Open navigation')" @click="openDrawer">
          <Icon name="menu" />
        </button>
        <span v-else-if="!configured.header?.length" class="flint-topbar-title">{{ title }}</span>
        <div class="flint-header-actions">
          <Link v-if="center" :href="center.url" class="flint-icon-button flint-operations-link"
                :aria-label="t('My operations')" :aria-description="hint" :title="hint">
            <Icon name="queue" /><span class="flint-operations-label">{{ t('My operations') }}</span>
            <strong v-if="center.unread">{{ center.unread }}</strong>
            <span v-else-if="center.active" class="flint-operations-active" />
          </Link>
          <ShellSlots :entries="configured.header" :props="props" />
          <NotificationBell v-if="notificationCenter" :center="notificationCenter" />
        </div>
      </div>
    </header>
    <dialog v-if="hasSidebar" id="flint-navigation-dialog" ref="dialog" class="flint-menu" :aria-label="t('Navigation')"
            @click="backdropClick($event) && closeNavigation(dialog)">
      <div class="flint-menu-body">
        <Brand :brand="brand" :href="dashboardUrl" :on-close="() => closeNavigation(dialog)" />
        <ShellSlots :entries="configured.sidebar" :props="{ ...props, onNavigate: select }" />
        <div class="flint-sidebar-footer"><ShellSlots :entries="configured.footer" :props="props" /></div>
      </div>
    </dialog>
    <main class="flint-main">
      <div v-if="layoutNotice" class="flint-layout-notice">
        <strong>{{ layoutNotice.text }}</strong>
        <div class="flint-actions">
          <a class="flint-button flint-button-secondary" :href="layoutNotice.linkUrl">{{ layoutNotice.linkLabel }}</a>
        </div>
      </div>
      <ShellSlots :entries="configured.breadcrumbs" :props="props" />
      <slot />
    </main>
    <footer v-if="configured.footer?.length" class="flint-panel-footer">
      <ShellSlots :entries="configured.footer" :props="props" />
    </footer>
  </div>
</template>
