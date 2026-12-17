<script setup lang="ts">
import { computed, toRef } from 'vue'
import {
  Alert, Button, FormField, Input, PageHeader, Panel, notify, useDraftGuard, useSectionEditor,
  type PageProps, type SectionDescriptor,
} from '@assurrussa/flint-vue'

const props = defineProps<PageProps<SectionDescriptor>>()
const { state, setValue, save, resolveConflict } = useSectionEditor(toRef(props, 'data'), {
  stoppedMessage: 'Reopen the session to check its current title before editing again.',
  onSaved: () => notify({ type: 'success', message: 'Session title saved.' }),
})
useDraftGuard(() => state.value.dirty || state.value.saving)
const titleError = computed(() =>
  state.value.errors.title || (!state.value.stopped && state.value.phase === 'error' ? state.value.message || 'Check the title.' : ''),
)
</script>

<template>
  <PageHeader
    :title="page.title"
    :back="page.back?.url ? { url: page.back.url, label: 'Back to sessions' } : undefined"
  />
  <Panel :padded="false">
    <form class="flint-form" @submit.prevent="save">
      <FormField id="session-title" label="Session title" :error="titleError">
        <Input
          id="session-title"
          :model-value="String(state.values.title ?? '')"
          :readonly="state.stopped"
          :aria-invalid="!!titleError || undefined"
          @update:model-value="setValue('title', String($event ?? ''))"
        />
      </FormField>
      <Alert v-if="state.stopped && state.message" tone="error">{{ state.message }}</Alert>
      <Alert
        v-if="state.conflict"
        tone="warning"
        :title="`Current title: ${String(state.conflict.values.title)}`"
      >
        <template #actions>
          <Button variant="secondary" @click="resolveConflict(false)">Use current title</Button>
          <Button @click="resolveConflict(true)">Keep my draft</Button>
        </template>
      </Alert>
      <footer class="flint-actions">
        <Button type="submit" :disabled="!state.canSave" :loading="state.saving">Save title</Button>
      </footer>
    </form>
  </Panel>
</template>
