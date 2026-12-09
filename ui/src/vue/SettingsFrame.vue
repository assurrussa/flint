<script setup lang="ts">
import { Link } from '@inertiajs/vue3'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/settings.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import SettingsNavigation from './SettingsNavigation.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & {
  title: string
  activeSettingsUrl?: string
  accountSection?: string
  back?: string
  backLabel?: string
}>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t(title)">
    <header class="flint-heading flint-settings-heading">
      <h1>{{ t('Settings') }}</h1>
      <Link v-if="back || profile?.profileUrl" class="flint-button flint-button-secondary flint-settings-back"
            :href="back || profile?.profileUrl || ''">
        <Icon name="back" />{{ t(backLabel || 'Back to profile') }}
      </Link>
    </header>
    <div class="flint-settings">
      <SettingsNavigation v-bind="props" />
      <div class="flint-settings-content">
        <h2 id="flint-settings-section" class="flint-settings-section-title">{{ t(title) }}</h2>
        <slot />
      </div>
    </div>
  </Shell>
</template>
