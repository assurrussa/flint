<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { watchPostEffect } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import SettingsNavigation from './SettingsNavigation.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { accountHTML: string, accountSection?: string }>()
const { t } = useLocale()

watchPostEffect(() => {
  if (props.accountHTML && window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
})
</script>

<template>
  <Shell v-bind="props" :title="t('Settings')">
    <header class="flint-heading flint-security-header">
      <h1>{{ t('Settings') }}</h1>
      <Link v-if="profile" class="flint-button flint-button-secondary" :href="profile.profileUrl">
        <Icon name="back" />{{ t('Back to profile') }}
      </Link>
    </header>
    <div class="flint-settings">
      <SettingsNavigation v-bind="props" />
      <section class="flint-security-content">
        <h2>{{ t(accountSection === 'account' ? 'Account' : 'Security') }}</h2>
        <!-- The server escapes all values inside this Flint-owned fragment. -->
        <div v-html="accountHTML"></div>
      </section>
    </div>
  </Shell>
</template>
