<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, nextTick, onMounted, onUnmounted, ref, useId, useTemplateRef } from 'vue'
import { favorites, toggleFavorite, watchFavorites } from '../shared/recordNavigation.ts'
import type { SlotProps } from '../shared/contracts.ts'
import { localizedTitle } from '../shared/locale.ts'
import { groupedNavigation, preventRepeatedEnter } from '../shared/navigation.ts'
import '../shared/navigation.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const nav = useTemplateRef<HTMLElement>('nav')
const version = ref(0)
let stop: (() => void) | undefined
onMounted(() => {
  stop = watchFavorites(nav.value!, restore => {
    version.value++
    if (restore) void nextTick(restore)
  })
})
onUnmounted(() => stop?.())
const pinned = computed(() => { void version.value; return favorites(props) })
const groups = computed(() => groupedNavigation(props, locale.value.language, pinned.value))
const groupPrefix = useId()
const folded = ref<string[]>([])
function toggleGroup(id: string) {
  folded.value = folded.value.includes(id) ? folded.value.filter(key => key !== id) : [...folded.value, id]
}
</script>

<template>
  <nav ref="nav" class="flint-nav" :aria-label="t('Administration')" @keydown="preventRepeatedEnter">
    <div v-for="(item, index) in groups" :key="'group' in item ? item.group.id : item.link.id ?? item.link.url"
         :class="'group' in item ? 'flint-nav-group' : 'flint-nav-single'"
         :role="'group' in item ? 'group' : undefined"
         :aria-label="'group' in item ? localizedTitle(locale.language, item.group) : undefined">
      <button v-if="'group' in item && !sidebarCollapsed" class="flint-nav-group-label" type="button"
              :data-flint-tooltip="item.group.tooltip && t(item.group.tooltip)"
              :aria-expanded="!folded.includes(item.group.id)" :aria-controls="groupPrefix + '-' + index"
              @click="toggleGroup(item.group.id)">
        <span>{{ localizedTitle(locale.language, item.group) }}</span><Icon name="down" />
      </button>
      <div class="flint-nav-items" :id="'group' in item ? groupPrefix + '-' + index : undefined"
           :inert="'group' in item && !sidebarCollapsed && folded.includes(item.group.id)">
        <div v-for="child in ('group' in item ? item.children : [item.link])" :key="child.id ?? child.url" class="flint-nav-entry">
          <Link :href="child.url" :title="child.help ? undefined : child.tooltip" :data-flint-tooltip="child.help" :aria-description="child.label || undefined"
                :aria-current="child.active || child.url === (activeUrl ?? active) ? 'page' : undefined" @click="onNavigate?.($event)">
            <Icon :name="child.icon" />
            <span class="flint-nav-label">{{ child.text }}</span>
            <span v-if="child.label" aria-hidden="true" class="flint-nav-badge" :data-tone="child.tone">{{ child.label }}</span>
          </Link>
          <button v-if="workspace?.url && child.id && !sidebarCollapsed" type="button" class="flint-pin" :data-flint-pin="child.id"
                  :aria-pressed="pinned.includes(child.id)"
                  :title="t(pinned.includes(child.id) ? 'Unpin {label}' : 'Pin {label}', { label: child.text })"
                  :aria-label="t(pinned.includes(child.id) ? 'Unpin {label}' : 'Pin {label}', { label: child.text })"
                  @click="toggleFavorite(props, child.id)">
            <Icon name="star" />
          </button>
        </div>
      </div>
    </div>
    <div v-if="homeUrl !== ''" class="flint-home-section">
      <a class="flint-home" :href="homeUrl ?? '/'" :title="sidebarCollapsed ? t('Back to application') : undefined" data-flint-exit>
        <Icon name="back" /><span class="flint-nav-label">{{ t('Back to application') }}</span>
      </a>
    </div>
  </nav>
</template>
