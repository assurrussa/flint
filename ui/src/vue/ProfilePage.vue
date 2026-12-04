<script setup lang="ts">
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Profile')" :active="profile?.profileUrl">
    <header class="flint-heading"><h1>{{ t('Profile') }}</h1></header>
    <section v-if="profile" class="flint-panel flint-section flint-profile">
      <dl>
        <template v-if="profile.name"><dt>{{ t('Name') }}</dt><dd>{{ profile.name }}</dd></template>
        <dt>{{ t('Email') }}</dt><dd>{{ profile.email }}</dd>
        <template v-if="profile.role"><dt>{{ t('Role') }}</dt><dd>{{ profile.role }}</dd></template>
      </dl>
    </section>
  </Shell>
</template>
