<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { favorites, toggleFavorite, watchFavorites } from '../shared/recordNavigation.ts'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { groupedNavigation } from '../shared/navigation.ts'
import '../shared/navigation.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const version = ref(0)
let stop: (() => void) | undefined
onMounted(() => { stop = watchFavorites(() => version.value++) })
onUnmounted(() => stop?.())
const pinned = computed(() => { void version.value; return favorites(props) })
const groups = computed(() => groupedNavigation(props, locale.value.language, pinned.value))
</script>

<template>
  <nav class="flint-nav" :aria-label="t('Administration')">
    <div v-for="item in groups" :key="'group' in item ? item.group.id : item.link.id ?? item.link.url"
         :class="'group' in item ? 'flint-nav-group' : 'flint-nav-single'"
         :role="'group' in item ? 'group' : undefined"
         :aria-label="'group' in item ? localized(locale.language, item.group.title, item.group.titles) : undefined">
      <span v-if="'group' in item" class="flint-nav-group-label" aria-hidden="true">
        {{ localized(locale.language, item.group.title, item.group.titles) }}
      </span>
      <div v-for="child in ('group' in item ? item.children : [item.link])" :key="child.id ?? child.url" class="flint-nav-entry">
        <Link :href="child.url" :title="sidebarCollapsed || child.label ? child.tooltip : undefined"
              :aria-description="child.label || undefined"
              :aria-current="child.active || child.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
          <Icon :name="child.icon" />
          <span class="flint-nav-label">{{ child.text }}</span>
          <span v-if="child.label" aria-hidden="true" class="flint-nav-badge" :data-tone="child.tone">{{ child.label }}</span>
        </Link>
        <button v-if="workspace?.url && child.id && !sidebarCollapsed" type="button" class="flint-pin"
                :aria-pressed="pinned.includes(child.id)"
                :title="t(pinned.includes(child.id) ? 'Unpin {label}' : 'Pin {label}', { label: child.text })"
                :aria-label="t(pinned.includes(child.id) ? 'Unpin {label}' : 'Pin {label}', { label: child.text })"
                @click="toggleFavorite(props, child.id)">
          <Icon name="star" />
        </button>
      </div>
    </div>
    <div v-if="homeUrl !== ''" class="flint-home-section">
      <a class="flint-home" :href="homeUrl ?? '/'" :title="sidebarCollapsed ? t('Back to application') : undefined" data-flint-exit>
        <Icon name="back" /><span class="flint-nav-label">{{ t('Back to application') }}</span>
      </a>
    </div>
  </nav>
</template>
