<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { ref, watch } from 'vue'

import type { ProfilePageProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { initials } from '../shared/navigation.ts'
import { csrfToken } from '../shared/request.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const { profileForm, ...props } = defineProps<ProfilePageProps>()
const { t, locale } = useLocale()
const draft = ref<Record<string, string>>({})
watch([() => props.profile, () => profileForm], ([profile, form]) => {
  draft.value = form
    ? Object.fromEntries(form.fields.map(field => [field.key, field.value]))
    : { name: profile && profile.name !== profile.email ? profile.name : '' }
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
          <p v-if="profile.name && profile.name !== profile.email">{{ profile.email }}</p>
        </div>
        <Link v-if="profile.settingsUrl" class="flint-button flint-button-secondary" :href="profile.settingsUrl">
          <Icon name="settings" />{{ t('Settings') }}
        </Link>
      </section>
      <div class="flint-profile-cards">
        <section class="flint-panel flint-section">
          <h2>{{ t('Contact information') }}</h2>
          <dl><dt>{{ t('Email') }}</dt><dd>{{ profile.email }}</dd></dl>
          <form v-if="profileForm" class="flint-account-form flint-profile-edit" :action="profileForm.url" method="post">
            <input name="_token" type="hidden" :value="csrfToken()">
            <div v-for="field in profileForm.fields" :key="field.key">
              <label>{{ localized(locale.language, field.label, field.labels) }}
                <input :name="field.key" :required="field.required" v-model="draft[field.key]"
                       :autocomplete="field.key === 'name' ? 'name' : undefined"
                       :aria-invalid="!!field.error" :aria-describedby="field.error ? 'profile-error-' + field.key : undefined">
              </label>
              <p v-if="field.error" class="flint-field-error" :id="'profile-error-' + field.key" role="alert">{{ field.error }}</p>
            </div>
            <button type="submit" class="flint-button">{{ t('Save profile') }}</button>
          </form>
          <details v-else-if="profile.editUrl" class="flint-profile-edit">
            <summary>{{ t('Edit profile') }}</summary>
            <form class="flint-account-form" :action="profile.editUrl" method="post">
              <input name="_token" type="hidden" :value="csrfToken()">
              <label>{{ t('Display name') }}<input name="name" required autocomplete="name" v-model="draft.name"></label>
              <button type="submit" class="flint-button">{{ t('Save name') }}</button>
            </form>
          </details>
        </section>
        <section v-if="profile.roles?.length || profile.role" class="flint-panel flint-section">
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
