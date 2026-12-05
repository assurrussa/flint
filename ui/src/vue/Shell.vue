<script setup lang="ts">
import { Head } from '@inertiajs/vue3'
import { computed, ref, useTemplateRef, watch } from 'vue'

import { currentAppearance } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import { backdropClick, closeNavigation, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
import Brand from './Brand.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import { installRolePreview, requestRolePreview } from '../shared/rolePreview.ts'
import ShellSlots from './ShellSlots.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<ShellProps & { title: string, active?: string }>()
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const closed = ref(sidebarClosed())
const drawerOpen = ref(false)
const configured = computed(() => props.slots ?? {})
const hasSidebar = computed(() => !!configured.value.sidebar?.length)
const { t, locale } = useLocale()
const preview = useTemplateRef<HTMLDivElement>('preview')
watch([preview, () => props.rolePreviewUrl, () => locale.value.language, () => props.rolePreviewReturn], ([container, endpoint, lang, returnTo], _, cleanup) => {
  if (container && endpoint) cleanup(installRolePreview(container, endpoint, t, lang, returnTo))
}, { flush: 'post' })
const sidebarState = computed(() => hasSidebar.value ? closed.value ? 'compact' : 'open' : 'none')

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
    <div v-if="rolePreviewUrl" ref="preview" class="flint-role-mount" />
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
        <div class="flint-header-actions"><ShellSlots :entries="configured.header" :props="props" /></div>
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
          <button v-if="layoutNotice.actionLabel && rolePreviewUrl" type="button" class="flint-button flint-button-secondary"
                  @click="requestRolePreview($event.currentTarget as HTMLElement)">{{ layoutNotice.actionLabel }}</button>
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
