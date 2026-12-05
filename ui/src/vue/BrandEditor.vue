<script setup lang="ts">
import type { Brand } from '../shared/contracts.ts'
import { csrfToken } from '../shared/request.ts'
import { useLocale } from './locale.ts'

defineProps<{ brand?: Brand }>()
const { t } = useLocale()
const modes = ['light', 'dark'] as const
</script>

<template>
  <section v-if="brand?.editUrl" class="flint-brand-editor">
    <h3>{{ t('Project brand') }}</h3>
    <form class="flint-account-form" method="post" :action="brand.editUrl" enctype="multipart/form-data">
      <input type="hidden" name="_token" :value="csrfToken()">
      <input type="hidden" name="revision" :value="brand.revision">
      <label>{{ t('Brand name') }}<input name="name" :value="brand.name" required></label>
      <p>{{ t('PNG or WebP, up to 1 MiB and 1024 × 1024 pixels.') }}</p>
      <div v-for="mode in modes" :key="mode">
        <label>{{ t(mode === 'light' ? 'Light theme logo' : 'Dark theme logo') }}
          <input type="file" :name="mode" accept="image/png,image/webp">
        </label>
        <label v-if="mode === 'light' ? brand.logoLightUrl : brand.logoDarkUrl" class="flint-account-check">
          <input type="checkbox" :name="'remove_' + mode" value="1">{{ t('Remove logo') }}
        </label>
      </div>
      <button class="flint-button" type="submit">{{ t('Save brand') }}</button>
    </form>
  </section>
</template>
