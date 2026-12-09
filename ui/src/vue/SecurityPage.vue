<script setup lang="ts">
import { watchPostEffect } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import SettingsFrame from './SettingsFrame.vue'

const props = defineProps<ShellProps & { accountHTML: string, accountSection?: string }>()

watchPostEffect(() => {
  if (props.accountHTML && window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
})
</script>

<template>
  <SettingsFrame v-bind="props" :title="accountSection === 'account' ? 'Account' : 'Security'"
                 :account-section="accountSection ?? 'security'">
    <section class="flint-security-content" aria-labelledby="flint-settings-section">
        <!-- The server escapes all values inside this Flint-owned fragment. -->
        <div v-html="accountHTML"></div>
    </section>
  </SettingsFrame>
</template>
