<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<{ onClose?: () => void }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-brand-row">
    <Link class="flint-brand" href="/admin" @click="onClose?.()">
      <span class="flint-brand-mark" aria-hidden="true">F</span>Flint
    </Link>
    <button v-if="onClose" class="flint-icon-button flint-menu-close" type="button"
            :title="t('Close navigation')" :aria-label="t('Close navigation')" @click="onClose">
      <Icon name="close" />
    </button>
  </div>
</template>
