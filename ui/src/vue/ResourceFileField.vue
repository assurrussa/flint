<script setup lang="ts">
import { computed, ref } from 'vue'
import type { FileRemoval } from '../shared/editor.ts'
import { fileFieldHint, fileUploadStatusLabel, fileUploadDiscardLabel } from '../shared/fileField.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import type { UploadStatus } from '../shared/tusUpload.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  id: string
  label: string
  config: FileFieldConfig
  required?: boolean
  errorId?: string
  disabled: boolean
  current?: string
  selected?: string
  upload?: UploadStatus
  removal?: FileRemoval
}>()
const emit = defineEmits<{ select: [value?: File], retry: [], 'toggle-removal': [] }>()
const { locale, t } = useLocale()
const input = ref<HTMLInputElement>()
const name = computed(() => props.upload?.name || props.selected)
const hint = computed(() => {
  const { formats, limit } = fileFieldHint(props.config, locale.value.language)
  return [formats, limit && t('Up to') + ' ' + limit].filter(Boolean).join(' · ')
})
const hintID = computed(() => hint.value ? props.id + '-file-hint' : undefined)
const describedBy = computed(() => [hintID.value, props.errorId].filter(Boolean).join(' ') || undefined)

function select(event: Event) {
  if (event.currentTarget instanceof HTMLInputElement) emit('select', event.currentTarget.files?.[0])
}

function discard() {
  if (input.value) input.value.value = ''
  emit('select')
  input.value?.focus()
}
</script>

<template>
  <div class="flint-file-field">
    <div class="flint-file-picker">
      <span class="flint-file-picker-icon"><Icon name="upload" /></span>
      <div class="flint-file-details">
        <span class="flint-file-name">{{ name || t(current ? 'Saved file' : 'No file selected') }}</span>
        <span v-if="hint" :id="hintID" class="flint-file-hint">{{ hint }}</span>
      </div>
      <span class="flint-file-choice" :data-disabled="disabled ? '' : undefined">
        <span aria-hidden="true">{{ t(name || current ? 'Replace file' : 'Choose file') }}</span>
        <input :id="id" ref="input" type="file" :accept="config.mediaTypes.join(',')" :disabled="disabled"
               :aria-invalid="!!errorId" :aria-required="required" :aria-describedby="describedBy" @change="select">
      </span>
    </div>
    <div v-if="upload" class="flint-file-section">
      <div role="status" class="flint-file-progress" :data-failed="upload.step === 'failed' ? '' : undefined">
        <span>{{ t(fileUploadStatusLabel[upload.step]) }}</span>
        <span v-if="upload.step === 'ready'" class="flint-file-hint">{{ t('Save this record to attach the file.') }}</span>
        <template v-if="upload.step === 'uploading'">
          <span aria-hidden="true">{{ Math.round(upload.percent) }}%</span>
          <progress max="100" :value="upload.percent" :aria-label="t('Uploading file')" />
        </template>
      </div>
      <div class="flint-file-actions">
        <button v-if="upload.step === 'failed'" type="button" class="flint-clear" :disabled="disabled" @click="emit('retry')">{{ t('Retry upload') }}</button>
        <button type="button" class="flint-clear" :disabled="disabled" @click="discard">{{ t(fileUploadDiscardLabel[upload.step]) }}</button>
      </div>
    </div>
    <div v-if="current || removal" class="flint-file-section">
      <template v-if="current">
        <span v-if="name" class="flint-file-hint">{{ t('Saved file') }}</span>
        <img v-if="config.preview === 'image'" :src="current" class="flint-file-preview" :alt="label">
        <video v-else-if="config.preview === 'video'" controls preload="metadata" class="flint-file-preview" :src="current" />
        <audio v-else-if="config.preview === 'audio'" controls preload="metadata" class="flint-file-preview" :src="current" />
        <a v-else :href="current" class="flint-file-download">{{ t('Download') }}</a>
      </template>
      <div v-if="removal" class="flint-file-actions">
        <span v-if="removal === 'staged'" role="status">{{ t('File will be removed when you save.') }}</span>
        <button class="flint-clear" :data-remove="removal === 'available' ? '' : undefined" type="button"
                :disabled="disabled" @click="emit('toggle-removal')">{{ t(removal === 'staged' ? 'Undo removal' : 'Remove file') }}</button>
      </div>
    </div>
  </div>
</template>
