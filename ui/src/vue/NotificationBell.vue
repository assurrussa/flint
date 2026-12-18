<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, inject, useTemplateRef, watch } from 'vue'

import { createInbox, type NotificationCenter } from '../shared/inbox.ts'
import '../shared/inbox.css'
import { closeDisclosure, handleDisclosure } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { notificationHistory, useInbox } from './inbox.ts'
import { useLocale } from './locale.ts'
import NotificationList from './NotificationList.vue'

const props = defineProps<{ center: NotificationCenter }>()
const { t } = useLocale()
const details = useTemplateRef<HTMLDetailsElement>('details')
const history = inject(notificationHistory, undefined)
const controller = computed(() => history?.value ?? createInbox(props.center))
const state = useInbox(() => controller.value)
const hint = computed(() => t('Unread notifications · {count}', { count: state.value.unread }))
watch(controller, (active, _, cleanup) => {
  if (details.value) details.value.open = false
  cleanup(active.start())
}, { immediate: true })
watch(details, (element, _, cleanup) => {
  if (element) cleanup(handleDisclosure(element))
})
</script>

<template>
  <details ref="details" class="flint-inbox" @toggle="controller.toggle(!!details?.open)">
    <summary class="flint-icon-button" role="button" :aria-label="t('Notifications')" :aria-description="hint" :title="hint">
      <Icon name="bell" />
      <strong v-if="state.unread" aria-hidden="true"><span class="flint-sr-only">{{ state.unread }}</span></strong>
    </summary>
    <div class="flint-inbox-popover">
      <div class="flint-inbox-heading">
        <strong>{{ t('Notifications') }}<span v-if="state.unread" :title="hint"><span class="flint-sr-only">{{ ' ' + t('Unread') + ' ' }}</span>{{ state.unread }}</span></strong>
        <Link :href="center.url" @click="closeDisclosure(details)">{{ t('All notifications') }}</Link>
      </div>
      <NotificationList :controller="controller" view="preview" />
    </div>
  </details>
</template>
