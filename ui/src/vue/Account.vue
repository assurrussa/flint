<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { useTemplateRef, watch } from 'vue'
import type { SlotProps } from '../shared/contracts.ts'
import { closeDisclosure, handleDisclosure, initials } from '../shared/navigation.ts'
import { csrfToken } from '../shared/request.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<SlotProps>()
const details = useTemplateRef<HTMLDetailsElement>('details')
const { t } = useLocale()
watch(details, (element, _, cleanup) => {
  if (element) cleanup(handleDisclosure(element))
})
</script>

<template>
  <details v-if="profile" ref="details" class="flint-account">
    <summary :aria-label="t('Profile')" :title="profile.name || profile.email">
      <span class="flint-avatar" aria-hidden="true">
        <img v-if="profile.avatarUrl" :src="profile.avatarUrl" alt="">
        <template v-else>{{ initials(profile.name, profile.email) }}</template>
      </span>
      <span class="flint-account-identity">
        <strong>{{ profile.name || profile.email }}</strong>
        <span v-if="profile.name && profile.name !== profile.email">{{ profile.email }}</span>
        <small v-if="profile.role">{{ profile.role }}</small>
      </span>
      <Icon name="down" />
    </summary>
    <div class="flint-header-menu flint-account-menu">
      <strong class="flint-account-menu-name">{{ profile.name || profile.email }}</strong>
      <Link :href="profile.profileUrl" @click="closeDisclosure(details)"><Icon name="profile" />{{ t('Profile') }}</Link>
      <Link v-if="profile.settingsUrl" :href="profile.settingsUrl" @click="closeDisclosure(details)">
        <Icon name="settings" />{{ t('Settings') }}
      </Link>
      <a v-if="profile.securityUrl" :href="profile.securityUrl"><Icon name="lock" />{{ t('Security') }}</a>
      <form v-if="profile.logoutUrl" :action="profile.logoutUrl" method="post" data-flint-exit>
        <input name="_token" type="hidden" :value="csrfToken()">
        <button type="submit"><Icon name="logout" />{{ t('Sign out') }}</button>
      </form>
    </div>
  </details>
</template>
