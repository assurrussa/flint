<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { groupedNavigation } from '../shared/navigation.ts'
import '../shared/navigation.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const groups = computed(() => groupedNavigation(props, locale.value.language))
</script>

<template>
  <nav class="flint-nav" :aria-label="t('Administration')">
    <template v-for="item in groups" :key="'group' in item ? item.group.id : item.link.id ?? item.link.url">
      <div v-if="'group' in item" class="flint-nav-group" role="group" :aria-label="localized(locale.language, item.group.title, item.group.titles)">
        <span class="flint-nav-group-label" aria-hidden="true">{{ localized(locale.language, item.group.title, item.group.titles) }}</span>
        <Link v-for="child in item.children" :key="child.id ?? child.url" :href="child.url"
              :title="sidebarCollapsed || child.label ? child.tooltip : undefined" :aria-description="child.label || undefined"
              :aria-current="child.active || child.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
          <Icon :name="child.icon" />
          <span class="flint-nav-label">{{ child.text }}</span>
          <span v-if="child.label" aria-hidden="true" class="flint-nav-badge" :data-tone="child.tone">{{ child.label }}</span>
        </Link>
      </div>
      <Link v-else :href="item.link.url"
            :title="sidebarCollapsed || item.link.label ? item.link.tooltip : undefined" :aria-description="item.link.label || undefined"
            :aria-current="item.link.active || item.link.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
        <Icon :name="item.link.icon" />
        <span class="flint-nav-label">{{ item.link.text }}</span>
        <span v-if="item.link.label" aria-hidden="true" class="flint-nav-badge" :data-tone="item.link.tone">{{ item.link.label }}</span>
      </Link>
    </template>
    <a v-if="homeUrl !== ''" class="flint-home" :href="homeUrl ?? '/'" :title="sidebarCollapsed ? t('Back to application') : undefined" data-flint-exit>
      <Icon name="back" /><span class="flint-nav-label">{{ t('Back to application') }}</span>
    </a>
  </nav>
</template>
