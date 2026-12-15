<script setup lang="ts">
import { computed, provide } from 'vue'

import type { ShellProps } from '../shared/contracts.ts'
import { createInbox } from '../shared/inbox.ts'
import Icon from './Icon.vue'
import { notificationHistory, useInbox } from './inbox.ts'
import { useLocale } from './locale.ts'
import NotificationList from './NotificationList.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
const controller = computed(() => createInbox(props.notificationCenter, true))
provide(notificationHistory, controller)
const state = useInbox(() => controller.value)
</script>

<template>
  <Shell v-bind="props" :title="t('Notifications')">
    <header class="flint-heading flint-inbox-title">
      <h1>{{ t('Notifications') }}</h1>
      <button v-if="!state.denied" type="button" class="flint-button flint-button-secondary" :disabled="state.history.loading || state.saving"
              @click="controller.reload('history')"><Icon name="refresh" />{{ t('Refresh') }}</button>
    </header>
    <section class="flint-panel flint-inbox-history">
      <NotificationList :controller="controller" view="history" />
    </section>
  </Shell>
</template>
