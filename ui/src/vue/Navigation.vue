<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
defineProps<SlotProps>()
const { locale, t } = useLocale()
</script>

<template>
  <nav class="flint-nav" :aria-label="t('Administration')">
    <Link v-for="link in navigation" :key="link.id ?? link.url" :href="link.url"
          :aria-current="link.active || link.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
      <Icon :name="link.url === '/admin' ? 'home' : link.url.startsWith('/admin/settings/') ? 'settings' : 'grid'" />
      <span>{{ localized(locale.language, link.title, link.titles) }}</span>
    </Link>
    <a class="flint-home" :href="homeUrl ?? '/'">{{ t('Back to application') }}</a>
  </nav>
</template>
