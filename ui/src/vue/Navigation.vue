<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { navigationIcon } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
defineProps<SlotProps>()
const { locale, t } = useLocale()
</script>

<template>
  <nav class="flint-nav" :aria-label="t('Administration')">
    <Link v-for="link in navigation" :key="link.id ?? link.url" :href="link.url"
          :title="sidebarCollapsed ? localized(locale.language, link.title, link.titles) : undefined"
          :aria-current="link.active || link.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
      <Icon :name="navigationIcon(link.url)" />
      <span class="flint-nav-label">{{ localized(locale.language, link.title, link.titles) }}</span>
    </Link>
    <a class="flint-home" :href="homeUrl ?? '/'" :title="sidebarCollapsed ? t('Back to application') : undefined" data-flint-exit>
      <Icon name="back" /><span class="flint-nav-label">{{ t('Back to application') }}</span>
    </a>
  </nav>
</template>
