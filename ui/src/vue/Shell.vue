<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
const Assistant = defineAsyncComponent(() => import('./Assistant.vue'))
import { Head, Link, usePage } from '@inertiajs/vue3'
import { computed, inject, ref, useTemplateRef, watch } from 'vue'

import { receiveDisplay } from '../shared/display.ts'
import { currentAppearance } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { registerIcons } from '../shared/icons.ts'
import { currentLocale } from '../shared/locale.ts'
import {
  backdropClick, closeDisclosure, closeNavigation, handleDisclosure, keyboardModifiesClick, localizedHeaderLinks, manageNavigation, headerGroups, observeShell, saveSidebar, sidebarClosed, sidebarStorageKey,
} from '../shared/navigation.ts'
import type { OperationCenter } from '../shared/operations.ts'
import Brand from './Brand.vue'
import { inlineInspection } from './inspection.ts'
import type { Inspection } from '../shared/inspector.ts'
import Inspector from './Inspector.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import ShellSlots from './ShellSlots.vue'

defineOptions({ inheritAttrs: false })
const props = defineProps<ShellProps & { title: string, active?: string, operationsSummary?: OperationCenter }>()
const page = usePage()
const inline = inject(inlineInspection, undefined)
const inspection = computed(() => inline?.value ? undefined : page.flash?.flintInspector as Inspection | undefined)
const trigger = useTemplateRef<HTMLButtonElement>('trigger')
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const sidebarKey = computed(() => sidebarStorageKey(props.workspace))
const closed = ref(sidebarClosed(sidebarKey.value))
const drawerOpen = ref(false)
const configured = computed(() => props.slots ?? {})
const hasSidebar = computed(() => !!configured.value.sidebar?.length)
const { locale, t } = useLocale()
const bar = useTemplateRef<HTMLElement>('bar')
const narrow = ref(window.innerWidth < 640)
const header = computed(() => headerGroups(configured.value.header, narrow.value))
watch([bar, sidebarKey], ([element, key], _, cleanup) => {
  if (element) cleanup(observeShell(element, value => { narrow.value = value }, value => { closed.value = value }, key))
})
const menuLabel = computed(() => t(narrow.value ? 'Quick links and preferences' : 'Quick links'))
const quickLinks = computed(() => localizedHeaderLinks(props.headerLinks, locale.value.language))
const linksMenu = ref<HTMLDetailsElement | null>(null)
watch(linksMenu, (element, _, cleanup) => {
  if (element) cleanup(handleDisclosure(element))
})
const sidebarState = computed(() => hasSidebar.value ? closed.value ? 'compact' : 'open' : 'none')

watch(() => props.icons, icons => { if (icons) registerIcons(icons) }, { immediate: true })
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
  saveSidebar(closed.value, sidebarKey.value)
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
    <header ref="bar" class="flint-topbar">
      <div class="flint-topbar-inner">
        <button v-if="hasSidebar" ref="trigger" class="flint-icon-button flint-menu-trigger" type="button"
                aria-haspopup="dialog" aria-controls="flint-navigation-dialog" :aria-expanded="drawerOpen"
                :aria-label="t('Open navigation')" :title="t('Open navigation')" @click="openDrawer">
          <Icon name="menu" />
        </button>
        <span v-else-if="!configured.header?.length && !quickLinks.length" class="flint-topbar-title">{{ title }}</span>
        <span v-if="hasSidebar" class="flint-topbar-brand" :title="brand?.name">{{ brand?.name || 'Flint' }}</span>
        <div class="flint-header-actions">
          <Assistant v-if="assistant" :key="JSON.stringify(assistant)" :config="assistant" />
          <template v-for="{ key, entries } in header" :key="key">
            <ShellSlots v-if="key !== 'links'" :entries="entries" :props="props" />
            <nav v-else-if="quickLinks.length || entries.length" class="flint-header-links" :aria-label="menuLabel">
              <Link v-if="quickLinks.length" class="flint-icon-button" :data-header-link="quickLinks[0].id" :href="quickLinks[0].url"
                :title="quickLinks[0].tooltip ? undefined : quickLinks[0].label" :data-flint-tooltip="quickLinks[0].tooltip" @click="closeDisclosure(linksMenu)">
                <Icon v-if="quickLinks[0].icon" :name="quickLinks[0].icon" />
                <span>{{ quickLinks[0].label }}</span>
                <strong v-if="quickLinks[0].count">{{ quickLinks[0].count }}</strong>
              </Link>
              <details :ref="el => { linksMenu = el as HTMLDetailsElement | null }" :class="{ 'flint-utilities': narrow }">
                <summary class="flint-icon-button" :aria-label="menuLabel" :title="menuLabel"><Icon name="more" /></summary>
                <div class="flint-header-menu">
                  <Link v-for="item in quickLinks" :key="item.id" :data-header-link="item.id" :href="item.url"
                    :title="item.tooltip ? undefined : item.label" :data-flint-tooltip="item.tooltip" @click="closeDisclosure(linksMenu)">
                    <Icon v-if="item.icon" :name="item.icon" />
                    <span>{{ item.label }}</span>
                    <strong v-if="item.count">{{ item.count }}</strong>
                  </Link>
                  <div v-if="narrow" class="flint-utility-content">
                    <ShellSlots :entries="entries" :props="props" />
                  </div>
                </div>
              </details>
            </nav>
          </template>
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
      <Inspector v-if="inspection?.header" :report="inspection" position="header" />
      <slot />
      <Inspector v-if="inspection?.footer" :report="inspection" position="footer" />
    </main>
    <footer v-if="configured.footer?.length" class="flint-panel-footer">
      <ShellSlots :entries="configured.footer" :props="props" />
    </footer>
  </div>
</template>
