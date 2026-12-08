<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3'
import { computed, ref } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import { invitationLabels, postInvitation, type InvitationSettingsScreen } from '../shared/invitationSettings.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { invitationSettings: InvitationSettingsScreen }>()
const { t } = useLocale()
const busy = ref(false)
const labels = computed(() => invitationLabels(props.invitationSettings.recovery))
const page = usePage()
const feedback = computed(() => page.flash?.invitationFeedback)

function submit(event: SubmitEvent, key: 'email' | 'id') {
  if (busy.value || !(event.currentTarget instanceof HTMLFormElement)) return
  busy.value = true
  postInvitation(router, event.currentTarget, key, () => { busy.value = false })
}
</script>

<template>
  <Shell v-bind="props" :title="t(labels.title)">
    <header class="flint-heading flint-monitor-heading">
      <h1>{{ t(labels.title) }}</h1>
      <Link :href="invitationSettings.back" class="flint-button flint-button-secondary">{{ t('Back to settings') }}</Link>
    </header>
    <div class="flint-invitation-settings">
      <p v-if="typeof feedback === 'string'" class="flint-panel flint-section" role="status">{{ t(feedback) }}</p>
      <form v-if="!invitationSettings.recovery" class="flint-panel flint-form" method="post"
        :action="invitationSettings.action" @submit.prevent="submit($event, 'email')">
        <p class="flint-field-hint">{{ t('Invitations expire after 24 hours. Roles can be assigned after acceptance.') }}</p>
        <div class="flint-field">
          <label for="flint-invitation-email">{{ t('Email') }}</label>
          <input id="flint-invitation-email" name="email" type="email" required maxlength="254" autocomplete="off">
        </div>
        <div><button class="flint-button" :disabled="busy" type="submit">{{ t('Send invitation') }}</button></div>
      </form>
      <section class="flint-panel flint-section" :aria-label="t(labels.list)">
        <h2 v-if="!invitationSettings.recovery">{{ t(labels.list) }}</h2>
        <p v-if="invitationSettings.unavailable" role="status">{{ t('Pending invitations could not be loaded.') }}</p>
        <div v-else-if="invitationSettings.rows.length" class="flint-table-wrap"><table class="flint-table">
          <thead><tr><th scope="col">{{ t('Email') }}</th><th scope="col">{{ t('Actions') }}</th></tr></thead>
          <tbody><tr v-for="row in invitationSettings.rows" :key="row.id"><td>{{ row.email }}</td><td>
            <form method="post" :action="invitationSettings.rowAction" @submit.prevent="submit($event, 'id')">
              <input name="id" type="hidden" :value="row.id">
              <button class="flint-button flint-button-secondary" :disabled="busy" type="submit">{{ t(labels.rowAction) }}</button>
            </form>
          </td></tr></tbody>
        </table></div>
        <p v-else>{{ t(labels.empty) }}</p>
      </section>
    </div>
  </Shell>
</template>
