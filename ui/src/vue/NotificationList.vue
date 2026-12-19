<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'

import { focusInbox, type InboxController, type InboxView } from '../shared/inbox.ts'
import { compactTime, monitorTime } from '../shared/monitor.ts'
import Icon from './Icon.vue'
import { useInbox } from './inbox.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ controller: InboxController, view: InboxView }>()
const { locale, t } = useLocale()
const state = useInbox(() => props.controller)
const feed = computed(() => state.value[props.view])
const page = computed(() => feed.value.page)
const busy = computed(() => !!feed.value.loading || state.value.saving)
</script>

<template>
  <p v-if="state.denied" class="flint-inbox-message" role="alert">{{ t(state.denied) }}</p>
  <div v-else :aria-busy="busy" class="flint-inbox-feed" tabindex="-1" @click.capture="focusInbox">
    <div class="flint-inbox-tools">
      <div v-if="view === 'history'" class="flint-inbox-filters" role="group" :aria-label="t('Notifications')">
        <button type="button" :aria-pressed="!state.unreadOnly" :disabled="busy" @click="controller.filter(false)">{{ t('All') }}</button>
        <button type="button" :aria-pressed="state.unreadOnly" :disabled="busy" @click="controller.filter(true)">{{ t('Unread') }}</button>
      </div>
      <button v-if="page?.readAllUrl && page.unread > 0" class="flint-inbox-action" type="button" :disabled="busy"
              @click="controller.mark(view)"><Icon name="check" />{{ t('Mark all as read') }}</button>
    </div>
    <p v-if="feed.error" class="flint-inbox-message" role="alert">
      {{ t(feed.error) }}
      <button type="button" class="flint-inbox-action" @click="controller.reload(view)">{{ t('Retry') }}</button>
    </p>
    <p v-if="feed.loading && !page" class="flint-inbox-message" role="status">{{ t('Loading notifications…') }}</p>
    <ul v-if="page?.items.length" class="flint-inbox-list">
      <li v-for="item in page.items" :key="item.id" :data-unread="!item.readAt">
        <div class="flint-inbox-content">
          <h2><Link v-if="item.url" :href="item.url">{{ item.title }}</Link><template v-else>{{ item.title }}</template></h2>
          <p>{{ item.message }}</p>
          <time :datetime="item.createdAt" :title="monitorTime(item.createdAt, true, locale.language)">
            <span aria-hidden="true">{{ compactTime(item.createdAt, locale.language) }}</span>
            <span class="flint-sr-only">{{ monitorTime(item.createdAt, true, locale.language) }}</span>
          </time>
        </div>
        <button v-if="!item.readAt" class="flint-inbox-action" type="button" :disabled="busy" :aria-description="item.title"
                @click="controller.mark(view, item)"><Icon name="check" />{{ t('Mark as read') }}</button>
      </li>
    </ul>
    <p v-else-if="page" class="flint-inbox-message" role="status">
      <Icon name="bell" />{{ t(view === 'history' && state.unreadOnly ? 'No unread notifications.' : 'No notifications yet.') }}
    </p>
    <div v-if="view === 'history' && (state.previous || page?.next)" class="flint-actions flint-inbox-paging">
      <button type="button" class="flint-button flint-button-secondary" :disabled="busy || !state.previous"
              @click="controller.previous()">{{ t('Previous') }}</button>
      <button type="button" class="flint-button flint-button-secondary" :disabled="busy || !page?.next"
              @click="controller.next()">{{ t('Next') }}</button>
    </div>
  </div>
</template>
