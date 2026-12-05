<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { groupedNavigation, navigationIcon } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<SlotProps>()
const groups = computed(() => groupedNavigation(props.navigation ?? [], props.navigationGroups))
const { locale, t } = useLocale()
</script>

<template>
  <nav class="flint-nav" :aria-label="t('Administration')">
    <template v-for="item in groups" :key="'group' in item ? item.group.id : item.link.id ?? item.link.url">
      <div v-if="'group' in item" class="flint-nav-group" role="group" :aria-label="localized(locale.language, item.group.title, item.group.titles)">
        <span class="flint-nav-group-label" aria-hidden="true">{{ localized(locale.language, item.group.title, item.group.titles) }}</span>
        <Link v-for="child in item.children" :key="child.id ?? child.url" :href="child.url"
              :title="sidebarCollapsed ? localized(locale.language, child.title, child.titles) : undefined"
              :aria-current="child.active || child.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
          <Icon :name="navigationIcon(child.url, child.id)" />
          <span class="flint-nav-label">{{ localized(locale.language, child.title, child.titles) }}</span>
        </Link>
      </div>
      <Link v-else :href="item.link.url"
            :title="sidebarCollapsed ? localized(locale.language, item.link.title, item.link.titles) : undefined"
            :aria-current="item.link.active || item.link.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
        <Icon :name="navigationIcon(item.link.url, item.link.id)" />
        <span class="flint-nav-label">{{ localized(locale.language, item.link.title, item.link.titles) }}</span>
      </Link>
    </template>
    <a v-if="!rolePreview" class="flint-home" :href="homeUrl ?? '/'" :title="sidebarCollapsed ? t('Back to application') : undefined" data-flint-exit>
      <Icon name="back" /><span class="flint-nav-label">{{ t('Back to application') }}</span>
    </a>
  </nav>
</template>
