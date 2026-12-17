<script setup lang="ts">
import { ref, useTemplateRef, watch } from 'vue'
import type { Brand } from '../shared/contracts.ts'
import { guardAccountForm } from '../shared/settingsDraft.ts'
import { csrfToken } from '../shared/request.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ brand?: Brand }>()
const nameDraft = ref('')
watch([() => props.brand?.name, () => props.brand?.revision, () => props.brand?.editUrl], ([name]) => {
  nameDraft.value = name ?? ''
}, { immediate: true })
const form = useTemplateRef<HTMLFormElement>('form')
watch([form, () => props.brand?.revision], ([node], _, onCleanup) => {
  const release = guardAccountForm(node)
  if (release) onCleanup(release)
}, { flush: 'post' })
const { t } = useLocale()
const modes = ['light', 'dark'] as const
</script>

<template>
  <section v-if="brand?.editUrl" class="flint-brand-editor">
    <h3>{{ t('Project brand') }}</h3>
    <form ref="form" class="flint-account-form" method="post" :action="brand.editUrl" enctype="multipart/form-data">
      <input type="hidden" name="_token" :value="csrfToken()">
      <input type="hidden" name="revision" :value="brand.revision">
      <label>{{ t('Brand name') }}<input name="name" v-model="nameDraft" required></label>
      <div class="flint-brand-files">
        <div v-for="mode in modes" :key="mode">
          <label>{{ t(mode === 'light' ? 'Light theme logo' : 'Dark theme logo') }}
            <input type="file" :name="mode" accept="image/png,image/webp" aria-describedby="flint-brand-file-help">
          </label>
          <label v-if="mode === 'light' ? brand.logoLightUrl : brand.logoDarkUrl" class="flint-account-check">
            <input type="checkbox" :name="'remove_' + mode" value="1">{{ t('Remove logo') }}
          </label>
        </div>
      </div>
      <p class="flint-field-hint" id="flint-brand-file-help">{{ t('PNG or WebP, up to 1 MiB and 1024 × 1024 pixels.') }}</p>
      <button class="flint-button" type="submit"><Icon name="check" />{{ t('Save brand') }}</button>
    </form>
  </section>
</template>
