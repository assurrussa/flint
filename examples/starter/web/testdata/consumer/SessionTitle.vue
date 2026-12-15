<script setup lang="ts">
import { onScopeDispose, ref, shallowRef } from 'vue'
import { Link } from '@inertiajs/vue3'
import { notify, panelRequest, type PageProps, type SectionDescriptor, type SectionResult } from '@assurrussa/flint-vue'

const props = defineProps<PageProps<SectionDescriptor>>()
const section = shallowRef(props.data)
const title = ref(String(props.data.values.title))
const conflict = shallowRef<SectionDescriptor>()
const error = ref('')
const status = ref<'ready' | 'saving' | 'closed'>('ready')
let active: AbortController | undefined
let edits = 0
onScopeDispose(() => active?.abort())

function edit() {
  edits++
  error.value = ''
}

async function save() {
  if (active || conflict.value || status.value !== 'ready') return
  const request = new AbortController()
  active = request
  error.value = ''
  status.value = 'saving'
  const submitted = edits
  try {
    const { response, data: result } = await panelRequest<SectionResult>(section.value.saveUrl, {
      method: 'PATCH', signal: request.signal, body: { snapshot: section.value.snapshot, values: { title: title.value } },
    })
    if (request.signal.aborted) return
    const latest = result?.sectionState?.sections[section.value.key]
    if (response.ok && latest) {
      section.value = latest
      if (submitted === edits) title.value = String(latest.values.title)
      notify({ type: 'success', message: 'Session title saved.' })
    } else if (response.status === 409 && latest) {
      conflict.value = latest
    } else if (response.status === 422 && result?.errorCodes?._form !== 'invalid_snapshot') {
      if (submitted === edits) error.value = result?.errors?.title ?? result?.message ?? 'Check the title.'
    } else {
      throw new Error()
    }
    status.value = 'ready'
  } catch {
    if (request.signal.aborted) return
    status.value = 'closed'
    error.value = 'Reopen the session to check its current title before editing again.'
  } finally {
    active = undefined
  }
}

function resolve(keepDraft: boolean) {
  if (!conflict.value) return
  if (!keepDraft) title.value = String(conflict.value.values.title)
  section.value = conflict.value
  conflict.value = undefined
}
</script>

<template>
  <Link v-if="page.back?.url" class="flint-link-back" :href="page.back.url">Back to sessions</Link>
  <header class="flint-heading"><h1>{{ page.title }}</h1></header>
  <form class="flint-panel flint-form" @submit.prevent="save">
    <label class="flint-field">Session title
      <input v-model="title" :readonly="status === 'closed'" @input="edit" />
    </label>
    <p v-if="error" role="alert" class="flint-field-error">{{ error }}</p>
    <div v-if="conflict">
      <p role="alert">Current title: {{ conflict.values.title }}</p>
      <div class="flint-actions">
        <button type="button" class="flint-button" @click="resolve(false)">Use current title</button>
        <button type="button" class="flint-button" @click="resolve(true)">Keep my draft</button>
      </div>
    </div>
    <footer class="flint-actions">
      <button class="flint-button" :disabled="status !== 'ready' || !!conflict || title === section.values.title">Save title</button>
    </footer>
  </form>
</template>
