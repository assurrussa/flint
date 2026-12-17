<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, ref, useTemplateRef, watch } from 'vue'

import type { ProfilePageProps } from '../shared/contracts.ts'
import { initials } from '../shared/navigation.ts'
import { csrfToken } from '../shared/request.ts'
import { singleProfileRole } from '../shared/settings.ts'
import { guardAccountForm } from '../shared/settingsDraft.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import ProfileForm from './ProfileForm.vue'
import Shell from './Shell.vue'

const { profileForm, ...props } = defineProps<ProfilePageProps>()
const { t } = useLocale()
const singleRole = computed(() => singleProfileRole(props.profile))
const contact = useTemplateRef<HTMLElement>('contact')
watch([contact, () => props.profile?.editUrl, () => profileForm?.url], ([node], _, onCleanup) => {
  const release = guardAccountForm(node?.querySelector('form') ?? null)
  if (release) onCleanup(release)
}, { flush: 'post' })
const nameDraft = ref('')
watch(() => props.profile, profile => {
  nameDraft.value = profile && profile.name !== profile.email ? profile.name : ''
}, { immediate: true })
</script>

<template>
  <Shell v-bind="props" :title="t('Profile')" :active="profile?.profileUrl">
    <header class="flint-heading"><h1>{{ t('Profile') }}</h1></header>
    <div v-if="profile" class="flint-profile">
      <section class="flint-panel flint-profile-header">
        <span class="flint-avatar flint-profile-avatar" aria-hidden="true">
          <img v-if="profile.avatarUrl" :src="profile.avatarUrl" alt="">
          <template v-else>{{ initials(profile.name, profile.email) }}</template>
        </span>
        <div class="flint-profile-identity">
          <h2>{{ profile.name || profile.email }}</h2>
          <ul v-if="singleRole" class="flint-role-list"><li>{{ profile.role ? t(singleRole) : singleRole }}</li></ul>
        </div>
        <Link v-if="profile.settingsUrl" class="flint-button flint-button-secondary" :href="profile.settingsUrl">
          <Icon name="settings" />{{ t('Settings') }}
        </Link>
      </section>
      <div class="flint-profile-cards">
        <section ref="contact" class="flint-panel flint-section">
          <h2>{{ t('Contact information') }}</h2>
          <dl v-if="profile.name && profile.name !== profile.email"><dt>{{ t('Email') }}</dt><dd>{{ profile.email }}</dd></dl>
          <ProfileForm v-if="profileForm" :native-form="profileForm" />
          <details v-else-if="profile.editUrl" class="flint-profile-edit">
            <summary>{{ t('Edit profile') }}</summary>
            <form class="flint-account-form" :action="profile.editUrl" method="post">
              <input name="_token" type="hidden" :value="csrfToken()">
              <label>{{ t('Display name') }}<input name="name" required autocomplete="name" v-model="nameDraft"></label>
              <button type="submit" class="flint-button">{{ t('Save name') }}</button>
            </form>
          </details>
        </section>
        <section v-if="!singleRole && (profile.roles?.length || profile.role)" class="flint-panel flint-section">
          <h2>{{ t('Account information') }}</h2>
          <dl><dt>{{ t('Role') }}</dt><dd>
            <ul class="flint-role-list">
              <li v-if="profile.role">{{ t(profile.role) }}</li>
              <li v-for="role in profile.roles" :key="JSON.stringify(role)">{{ role.name }}<small v-if="role.scope">{{ role.scope }}</small></li>
            </ul>
          </dd></dl>
        </section>
      </div>
    </div>
  </Shell>
</template>
