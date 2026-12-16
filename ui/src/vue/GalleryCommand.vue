<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { galleryCommand, type GalleryRoutes } from '../shared/galleryCommand.ts'
import { useCommandEditor, useDraftGuard } from './composables.ts'
import { useLocale } from './locale.ts'
import Modal from './Modal.vue'
import Button from './Button.vue'
import FormField from './FormField.vue'

const props = defineProps<{ routes: GalleryRoutes; quantity: number }>()
const emit = defineEmits<{ apply: [quantity: number] }>()
const { t } = useLocale()
const { state, setValue, preview, confirm } = useCommandEditor({ quantity: 25 }, galleryCommand(props.routes))
const requested = computed(() => Number(state.value.values.quantity))
const input = ref<HTMLInputElement>()
const error = computed(() => state.value.errors.quantity)
useDraftGuard(() => state.value.dirty || state.value.busy)
watch(() => state.value.applied, applied => { if (applied) emit('apply', requested.value) })
watch(error, invalid => { if (invalid) input.value?.focus() }, { flush: 'post' })
async function cancel() {
  setValue('quantity', requested.value)
  await nextTick()
  input.value?.focus()
}
</script>

<template>
  <form class="flint-panel flint-section flint-gallery-stock" aria-labelledby="gallery-stock" @submit.prevent="preview">
    <div>
      <h2 id="gallery-stock">{{ t('Stock adjustment') }}</h2>
      <p id="gallery-current">{{ t('Desk lamp') }} · LT-002 · {{ t('In stock') }} · {{ quantity }}</p>
    </div>
    <div class="flint-gallery-adjust">
      <FormField id="gallery-quantity" :label="t('New quantity')" :error="error && t(error)">
        <input id="gallery-quantity" ref="input" type="number" :value="requested" :disabled="state.locked || state.applied"
          :aria-invalid="!!error" :aria-describedby="error ? 'gallery-quantity-error' : 'gallery-current'"
          @input="setValue('quantity', Number(($event.target as HTMLInputElement).value))" />
      </FormField>
      <p v-if="state.applied" role="status">{{ t('Sample table updated.') }}</p>
      <Button v-else type="submit" aria-haspopup="dialog" :loading="state.busy" :disabled="!state.canPreview">{{ t('Preview change') }}</Button>
    </div>
    <p v-if="state.message && !error" class="flint-alert" role="alert">{{ t(state.message) }}</p>
    <Modal :title="t('Confirm stock adjustment')" :open="!!state.confirmation" @close="cancel">
      <p>{{ state.confirmation?.summary }}</p>
      <template #actions>
        <Button variant="secondary" @click="cancel">{{ t('Cancel') }}</Button>
        <Button @click="confirm">{{ t('Apply change') }}</Button>
      </template>
    </Modal>
  </form>
</template>
