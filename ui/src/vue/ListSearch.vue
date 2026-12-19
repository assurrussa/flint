<script setup lang="ts">
import { ref } from 'vue'

import { preventRepeatedEnter } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ label: string; value: string; busy: boolean }>()
const emit = defineEmits<{ search: [term: string] }>()
const { t } = useLocale()
const draft = ref(props.value)
</script>

<template>
  <form class="flint-list-search" role="search" @keydown="preventRepeatedEnter" @submit.prevent="!busy && emit('search', draft)">
    <input autocomplete="off" type="search" name="search" v-model="draft" :aria-label="label" :placeholder="label">
    <Icon name="search" />
    <button class="flint-button flint-button-secondary" type="submit" :disabled="busy">{{ t('Search') }}</button>
    <button class="flint-list-clear" type="button" :disabled="busy" :data-applied="!!value || undefined"
            :aria-label="t('Clear search')" :title="t('Clear search')" @click="emit('search', '')"><Icon name="close" /></button>
  </form>
</template>
