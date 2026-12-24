<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, defineAsyncComponent, ref, shallowRef, watch } from 'vue'

import { SelectionForm as Form } from '../form/vue/index.ts'
import { localizedTitle } from '../shared/locale.ts'
import { pageBack, pageShell } from '../shared/page.ts'
import { createStandaloneForm, formProps, standaloneChoices, standaloneDrafts, type StandaloneFormProps } from '../shared/standaloneForm.ts'
import ChoicePicker from './ChoicePicker.vue'
import { focusFirstInvalid } from '../shared/writeState.ts'
import Alert from './Alert.vue'
import Button from './Button.vue'
import { useDraftGuard, useLocale } from './composables.ts'
import PageHeader from './PageHeader.vue'
import Panel from './Panel.vue'
import Shell from './Shell.vue'

const props = defineProps<StandaloneFormProps>()
const FieldDraft = defineAsyncComponent(() => import('./TranslationDraft.vue'))
const { locale, t } = useLocale()
const title = computed(() => localizedTitle(locale.value.language, props.form))
const container = ref<HTMLDivElement>()
let editor = createStandaloneForm(props.form)
const state = shallowRef(editor.getState())
const drafts = computed(() => standaloneDrafts(props, state.value, editor.change))
watch(() => props.form.url, (_, previous, cleanup) => {
  if (previous !== undefined) editor = createStandaloneForm(props.form)
  state.value = editor.getState()
  cleanup(editor.subscribe(() => { state.value = editor.getState() }))
}, { immediate: true, flush: 'sync' })

useDraftGuard(() => state.value.dirty || state.value.busy)
watch(() => state.value.validation, count => {
  if (count) focusFirstInvalid(container.value)
}, { flush: 'post' })
watch(() => state.value.saved, saved => {
  if (saved) void editor.leave(router, locale.value.language)
}, { flush: 'post' })
</script>

<template>
  <Shell v-bind="pageShell(props)" :title="title">
    <div class="flint-edit" ref="container">
      <PageHeader :title="title" :back="pageBack(props, form.back, locale.language)" />
      <Panel>
        <Form v-bind="formProps(form, state, t)" @change="editor.change" @selection="editor.change" @keyvalue="editor.change" @submit="editor.submit">
          <template #selection="{ field }">
            <ChoicePicker v-bind="standaloneChoices(field)" :model-value="field.selected"
                          @update:model-value="Array.isArray($event) && editor.change(field.key, $event)" />
          </template>
          <template #default>
          <FieldDraft v-for="draft in drafts" :key="draft.target.key" :target="draft.target"
                      :max-length="draft.maxLength" @accept="draft.accept" />
          <p v-if="state.message" role="alert" tabindex="-1" class="flint-alert">{{ t(state.message) }}</p>
          <Alert v-if="state.retryReturn" tone="success">
            {{ t('Changes saved. Continue to return to the previous page.') }}
            <template #actions>
              <Button :loading="state.leaving" @click="editor.leave(router, locale.language)">{{ t('Continue') }}</Button>
            </template>
          </Alert>
          <footer v-else class="flint-actions">
            <Button type="submit" icon="check" :disabled="state.disabled" :loading="state.busy">
              {{ t(state.busy ? 'Saving changes…' : form.submit) }}
            </Button>
          </footer>
          </template>
        </Form>
      </Panel>
    </div>
  </Shell>
</template>
