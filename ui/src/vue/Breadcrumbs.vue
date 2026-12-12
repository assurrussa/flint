<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import type { SlotProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<SlotProps>()
const { locale, t } = useLocale()
</script>

<template>
  <nav v-if="breadcrumbs?.length" class="flint-breadcrumbs" :aria-label="t('Breadcrumbs')">
    <ol>
      <li v-for="(crumb, index) in breadcrumbs" :key="index">
        <Icon v-if="index > 0" name="chevron" />
        <Link v-if="crumb.url && index < breadcrumbs.length - 1" :href="crumb.url" :on-success="crumb.onSuccess">
          {{ localized(locale.language, crumb.title, crumb.titles) }}
        </Link>
        <span v-else :aria-current="index === breadcrumbs.length - 1 ? 'page' : undefined">
          {{ localized(locale.language, crumb.title, crumb.titles) }}
        </span>
      </li>
    </ol>
  </nav>
</template>
