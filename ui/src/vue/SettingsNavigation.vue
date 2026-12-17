<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, ref, useTemplateRef } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { activeSetting, settingsNavigation, type SettingsLink } from '../shared/settings.ts'
import '../shared/settings.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps & { accountSection?: string, activeSettingsUrl?: string }>()
const { locale, t } = useLocale()
const groups = computed(() => settingsNavigation(props.settingsItems ?? [], props.profile))
const toggle = useTemplateRef<HTMLButtonElement>('toggle')
const open = ref(false)
const active = (link: SettingsLink) => activeSetting(link, props.settingsSection, props.accountSection, props.activeSettingsUrl)
const current = computed(() => groups.value.flatMap(group => group.links).find(active))
function close() {
  if (!open.value) return
  open.value = false
  toggle.value?.focus({ preventScroll: true })
}
function follow(event: MouseEvent) {
  if (event.target instanceof Element && event.target.closest('a')) close()
}
</script>

<template>
  <nav v-if="groups.length" class="flint-settings-nav" :aria-label="t('Settings')" :data-open="open"
       @keydown.esc="close" @click="follow">
    <button ref="toggle" type="button" class="flint-button flint-button-secondary flint-settings-toggle"
            :aria-expanded="open" @click="open = !open">
      <span class="flint-sr-only">{{ t('Settings sections') }}</span>
      {{ current ? localized(locale.language, t(current.title), current.titles) : t('Settings') }}
      <Icon name="chevron" />
    </button>
    <div v-for="group in groups" :key="group.title" class="flint-settings-group">
      <p>{{ t(group.title) }}</p>
      <ul>
        <li v-for="link in group.links" :key="link.id">
          <Link v-if="link.section || link.inertia" :href="link.url" :preserve-state="!!link.section" :preserve-scroll="!!link.section"
                :aria-current="active(link) ? 'page' : undefined">
            {{ localized(locale.language, t(link.title), link.titles) }}
          </Link>
          <a v-else :href="link.url" :aria-current="active(link) ? 'page' : undefined">
            {{ localized(locale.language, t(link.title), link.titles) }}
          </a>
        </li>
      </ul>
    </div>
  </nav>
</template>
