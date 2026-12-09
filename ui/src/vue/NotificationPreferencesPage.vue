<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3'
import { computed, ref } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import {
  notificationFeedback, postNotificationPreference, selectedNotificationChannel, type NotificationPreferencesScreen,
} from '../shared/notificationPreferences.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { notificationPreferences: NotificationPreferencesScreen }>()
const { t } = useLocale()
const busy = ref(false)
const error = ref('')
const page = usePage()
const message = computed(() => notificationFeedback(page.flash?.notificationFeedback))

function submit(event: SubmitEvent) {
  if (busy.value || !(event.currentTarget instanceof HTMLFormElement)) return
  error.value = ''
  postNotificationPreference(router, event.currentTarget, value => { error.value = value }, () => { busy.value = true }, () => { busy.value = false })
}
</script>

<template>
  <Shell v-bind="props" :title="t('Notifications')">
    <header class="flint-heading flint-monitor-heading">
      <h1>{{ t('Notifications') }}</h1>
      <Link :href="notificationPreferences.back" class="flint-button flint-button-secondary">{{ t('Back to settings') }}</Link>
    </header>
    <div class="flint-settings-stack">
      <p class="flint-field-hint">{{ t('Choose a channel for each notification. Only verified contacts are available.') }}</p>
      <p v-if="error" class="flint-panel flint-section" role="alert">{{ t(error) }}</p>
      <p v-else-if="message" class="flint-panel flint-section" role="status">{{ t(message) }}</p>
      <form v-for="row in notificationPreferences.rows" :key="row.id" class="flint-panel flint-form" method="post"
        :action="notificationPreferences.action" @submit.prevent="submit">
        <h2>{{ row.title }}</h2>
        <p v-if="row.required" class="flint-field-hint">{{ t('Required notification.') }}</p>
        <input name="event" type="hidden" :value="row.id">
        <div class="flint-field">
          <label :for="'flint-notification-' + row.id">{{ t('Channel for') }} {{ row.title }}</label>
          <select :key="selectedNotificationChannel(row)" :id="'flint-notification-' + row.id" name="channel" required>
            <option v-for="option in row.options" :key="option.value" :value="option.value"
              :selected="option.selected" :disabled="option.unavailable">{{ option.label }}</option>
          </select>
        </div>
        <div><button class="flint-button" type="submit" :disabled="busy">{{ t('Save') }}</button></div>
      </form>
      <form v-if="notificationPreferences.canTest" class="flint-panel flint-form" method="post"
        :action="notificationPreferences.testAction" @submit.prevent="submit">
        <h2>{{ t('Test Telegram') }}</h2>
        <p class="flint-field-hint">{{ t('Send a test only to your verified contact. Regular notifications and sign-in codes are not affected.') }}</p>
        <div><button class="flint-button flint-button-secondary" type="submit" :disabled="busy">{{ t('Send Telegram test') }}</button></div>
      </form>
    </div>
  </Shell>
</template>
