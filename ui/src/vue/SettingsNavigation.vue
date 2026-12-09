<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { settingsNavigation } from '../shared/settings.ts'
import '../shared/settings.css'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps & { accountSection?: string, activeSettingsUrl?: string }>()
const { locale, t } = useLocale()
const groups = computed(() => settingsNavigation(props.settingsItems ?? [], props.profile))
</script>

<template>
  <nav v-if="groups.length" class="flint-settings-nav" :aria-label="t('Settings')">
    <div v-for="group in groups" :key="group.title" class="flint-settings-group">
      <p>{{ t(group.title) }}</p>
      <ul>
        <li v-for="link in group.links" :key="link.id">
          <Link v-if="link.section || link.inertia" :href="link.url" :preserve-state="!!link.section" :preserve-scroll="!!link.section"
                :aria-current="(link.section ? link.section === settingsSection : (link.id === accountSection || link.url === activeSettingsUrl)) ? 'page' : undefined">
            {{ localized(locale.language, t(link.title), link.titles) }}
          </Link>
          <a v-else :href="link.url" :aria-current="(link.id === accountSection || link.url === activeSettingsUrl) ? 'page' : undefined">
            {{ localized(locale.language, t(link.title), link.titles) }}
          </a>
        </li>
      </ul>
    </div>
  </nav>
</template>
