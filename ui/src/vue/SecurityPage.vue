<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { watchPostEffect } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { accountHTML: string }>()
const { t } = useLocale()

watchPostEffect(() => {
  if (props.accountHTML && window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
})
</script>

<template>
  <Shell v-bind="props" :title="t('Account security')">
    <header class="flint-heading flint-security-header">
      <h1>{{ t('Account security') }}</h1>
      <Link v-if="profile" class="flint-button flint-button-secondary" :href="profile.profileUrl">
        <Icon name="back" />{{ t('Back to profile') }}
      </Link>
    </header>
    <!-- Flint renders this fragment from its own escaped server template. -->
    <div class="flint-security-content" v-html="accountHTML"></div>
  </Shell>
</template>
