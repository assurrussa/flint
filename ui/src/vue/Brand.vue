<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { keyboardModifiesClick } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<{ expanded?: boolean, onToggle?: () => void, onClose?: () => void }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-brand-row">
    <Link class="flint-brand" href="/admin" @click="!keyboardModifiesClick($event) && onClose?.()">
      <span class="flint-brand-mark" aria-hidden="true">F</span><span>Flint</span>
    </Link>
    <button v-if="onToggle" class="flint-icon-button flint-sidebar-trigger" type="button"
            :aria-label="t(expanded ? 'Close navigation' : 'Open navigation')"
            :title="t(expanded ? 'Close navigation' : 'Open navigation')"
            :aria-expanded="expanded" aria-controls="flint-sidebar" @click="onToggle">
      <Icon name="sidebar" />
    </button>
    <button v-if="onClose" class="flint-icon-button flint-menu-close" type="button"
            :title="t('Close navigation')" :aria-label="t('Close navigation')" @click="onClose">
      <Icon name="close" />
    </button>
  </div>
</template>
