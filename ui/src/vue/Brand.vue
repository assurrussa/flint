<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/vue3'
import type { Brand } from '../shared/contracts.ts'
import { keyboardModifiesClick } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<{ brand?: Brand, href?: string, expanded?: boolean, onToggle?: () => void, onClose?: () => void }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-brand-row">
    <Link class="flint-brand" :href="href || panelURL()" :title="brand?.name || 'Flint'"
          @click="!keyboardModifiesClick($event) && onClose?.()">
      <template v-if="brand?.logoLightUrl || brand?.logoDarkUrl">
        <img class="brand-logo brand-logo-light" :src="brand.logoLightUrl || brand.logoDarkUrl" alt="">
        <img class="brand-logo brand-logo-dark" :src="brand.logoDarkUrl || brand.logoLightUrl" alt="">
      </template>
      <img v-else-if="brand?.logoUrl" class="brand-logo" :src="brand.logoUrl" alt="">
      <span v-else class="flint-brand-mark" aria-hidden="true">{{ [...(brand?.name || 'Flint')][0] }}</span>
      <span>{{ brand?.name || 'Flint' }}</span>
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
