<script setup lang="ts">
import type { PendingUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import ResourceFileField from './ResourceFileField.vue'

withDefaults(defineProps<{
  id: string
  label: string
  config: FileFieldConfig
  previewAside?: boolean
  required?: boolean
  errorId?: string
  disabled?: boolean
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
}>(), {
  previewAside: false,
  disabled: false,
  readOnly: false,
})

const emit = defineEmits<{ select: [value?: File, processing?: boolean]; retry: []; adopt: []; 'toggle-removal': [] }>()
</script>

<template>
  <ResourceFileField
    :id="id"
    :label="label"
    :config="config"
    :preview-aside="previewAside"
    :required="required"
    :error-id="errorId"
    :disabled="disabled"
    :read-only="readOnly"
    :current="current"
    :selected="selected"
    :upload="upload"
    :pending="pending"
    :saved-processing="savedProcessing"
    :removal="removal"
    :can-process="canProcess"
    :processing-required="processingRequired"
    :retry-processing="retryProcessing"
    @select="(value, processing) => emit('select', value, processing)"
    @retry="emit('retry')"
    @adopt="emit('adopt')"
    @toggle-removal="emit('toggle-removal')"
  />
</template>
