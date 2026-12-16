<script setup lang="ts">
import { computed, watch } from 'vue'
import { galleryCommand, type GalleryRoutes } from '../shared/galleryCommand.ts'
import { useCommandEditor, useDraftGuard } from './composables.ts'
import { useLocale } from './locale.ts'
import Modal from './Modal.vue'
import Button from './Button.vue'

const props = defineProps<{ routes: GalleryRoutes }>()
const emit = defineEmits<{ apply: [quantity: number] }>()
const { t } = useLocale()
const { state, setValue, preview, confirm } = useCommandEditor({ quantity: 25 }, galleryCommand(props.routes))
const quantity = computed(() => Number(state.value.values.quantity))
useDraftGuard(() => state.value.dirty || state.value.busy)
watch(() => state.value.applied, applied => { if (applied) emit('apply', quantity.value) })
const cancel = () => setValue('quantity', quantity.value)
</script>

<template>
  <form class="flint-panel flint-section" @submit.prevent="preview">
    <h2>{{ t('Stock adjustment') }}</h2>
    <div class="flint-field">
      <label for="gallery-quantity">{{ t('New quantity') }} · LT-002</label>
      <input id="gallery-quantity" type="number" :value="quantity" :disabled="state.busy || state.applied"
             @input="setValue('quantity', Number(($event.target as HTMLInputElement).value))" />
    </div>
    <p v-if="state.errors.quantity" role="alert">{{ t(state.errors.quantity) }}</p>
    <p v-if="state.message" role="status">{{ t(state.message) }}</p>
    <p v-if="state.applied" role="status">{{ t('Sample table updated.') }}</p>
    <Button v-else type="submit" :loading="state.busy" :disabled="state.phase === 'unknown'">{{ t('Preview change') }}</Button>
    <Modal :title="t('Confirm stock adjustment')" :open="!!state.confirmation" @close="cancel">
      <p>{{ state.confirmation?.summary }}</p>
      <template #actions>
        <Button variant="secondary" @click="cancel">{{ t('Cancel') }}</Button>
        <Button @click="confirm">{{ t('Apply change') }}</Button>
      </template>
    </Modal>
  </form>
</template>
