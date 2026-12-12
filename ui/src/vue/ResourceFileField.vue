<script setup lang="ts">
import { computed, ref } from 'vue'
import type { PendingUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import { fileFieldHint, fileUploadUsesEditor, fileUploadStatusLabel, fileUploadDiscardLabel, mediaProcessingLabel, pendingUploadExpiry, savedFileProcessingLabel } from '../shared/fileField.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import { uploadUpdatesLabel } from '../shared/tusRealtime.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  id: string
  previewAside?: boolean
  label: string
  config: FileFieldConfig
  required?: boolean
  errorId?: string
  disabled: boolean
  readOnly?: boolean
  current?: string
  selected?: string
  upload?: UploadStatus
  pending?: PendingUpload
  savedProcessing?: MediaProcessingStatus
  removal?: FileRemoval
  canProcess?: boolean
  processingRequired?: boolean
  retryProcessing?: () => void
}>()
const emit = defineEmits<{ select: [value?: File, processing?: boolean], retry: [], adopt: [], 'toggle-removal': [] }>()
const { locale, t } = useLocale()
const input = ref<HTMLInputElement>()
const processing = ref(false)
const background = computed(() => props.upload ? props.upload.processing : props.savedProcessing)
const name = computed(() => props.upload?.name || props.selected)
const editorOnly = computed(() => fileUploadUsesEditor(props.config))
const offersProcessing = computed(() => !props.readOnly && !editorOnly.value && (props.canProcess || !!props.config.processingMode))
const automatic = computed(() => props.processingRequired || props.config.processingMode === 'automatic')
const hint = computed(() => {
  if (editorOnly.value) return t('Upload MP4 through the text editor.')
  const { formats, limit } = fileFieldHint(props.config, locale.value.language)
  return [formats, limit && t('Up to') + ' ' + limit].filter(Boolean).join(' · ')
})
const hintID = computed(() => hint.value ? props.id + '-file-hint' : undefined)
const describedBy = computed(() => [hintID.value, props.errorId].filter(Boolean).join(' ') || undefined)

function select(event: Event) {
  if (event.currentTarget instanceof HTMLInputElement) emit('select', event.currentTarget.files?.[0], processing.value && offersProcessing.value)
}

function chooseProcessing(event: Event) {
  if (!(event.currentTarget instanceof HTMLInputElement)) return
  processing.value = event.currentTarget.checked
  const file = input.value?.files?.[0]
  if (props.config.mode === 'multipart' && file) emit('select', file, processing.value)
}

function discard() {
  if (input.value) input.value.value = ''
  emit('select')
  input.value?.focus()
}
</script>

<template>
  <div class="flint-file-field">
    <div v-if="!readOnly" class="flint-file-picker">
      <span class="flint-file-picker-icon"><Icon name="upload" /></span>
      <div class="flint-file-details">
        <span class="flint-file-name">{{ name || t(current ? 'Saved file' : 'No file selected') }}</span>
        <span v-if="hint" :id="hintID" class="flint-file-hint">{{ hint }}</span>
      </div>
      <span class="flint-file-choice" :data-disabled="disabled || editorOnly ? '' : undefined">
        <span aria-hidden="true">{{ t(name || current ? 'Replace file' : 'Choose file') }}</span>
        <input :id="id" ref="input" type="file" :accept="config.mediaTypes.join(',')" :disabled="disabled || editorOnly"
               :aria-invalid="!!errorId" :aria-required="required" :aria-describedby="describedBy" @change="select">
      </span>
    </div>
    <div v-if="pending" class="flint-file-section">
      <span>{{ t('Prepared file') }} · {{ pending.name }}</span>
      <span class="flint-file-hint">{{ t('Available until') }} <time :datetime="pending.expiresAt">{{ pendingUploadExpiry(pending.expiresAt, locale.language) }}</time></span>
      <div class="flint-file-actions"><button type="button" class="flint-clear" :disabled="disabled" @click="emit('adopt')">{{ t('Use this file') }}</button></div>
    </div>
    <div v-if="offersProcessing" class="flint-file-section">
      <span v-if="automatic">{{ t(config.mode === 'multipart' ? 'New files are processed automatically.' : 'New MP4 uploads automatically get a compressed copy.') }}</span>
      <label v-else class="flint-file-processing">
        <input :checked="processing" type="checkbox" :disabled="disabled || !!upload" @change="chooseProcessing">
        {{ t('Create a compressed copy') }}
      </label>
      <span class="flint-file-hint">{{ t('The file can be saved before processing finishes.') }}</span>
    </div>
    <div v-if="upload" class="flint-file-section">
      <div role="status" class="flint-file-progress" :data-failed="upload.step === 'failed' ? '' : undefined">
        <span>{{ t(fileUploadStatusLabel[upload.step]) }}</span>
        <span v-if="upload.updates" class="flint-file-hint" :data-upload-updates="upload.updates">{{ t(uploadUpdatesLabel[upload.updates]) }}</span>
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
    <div v-if="background" class="flint-file-section">
      <div role="status" class="flint-file-progress">
        <span>{{ t((readOnly ? savedFileProcessingLabel : mediaProcessingLabel)[background.state]) }}</span>
        <span v-if="background.updates" class="flint-file-hint" :data-upload-updates="background.updates">{{ t(uploadUpdatesLabel[background.updates]) }}</span>
      </div>
      <a v-if="background.copyUrl" class="flint-file-download" :href="background.copyUrl">{{ t(readOnly ? 'Download processed file' : 'Download compressed copy') }}</a>
      <button v-if="!upload && !selected && removal !== 'staged' && background.retryable && retryProcessing"
        type="button" class="flint-clear" :disabled="disabled" @click="retryProcessing()">{{ t(readOnly ? 'Retry processing' : 'Retry compressed copy') }}</button>
    </div>
    <div v-if="current || removal" class="flint-file-section">
      <span v-if="current && name" class="flint-file-hint">{{ t('Saved file') }}</span>
      <template v-if="current && !previewAside">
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
