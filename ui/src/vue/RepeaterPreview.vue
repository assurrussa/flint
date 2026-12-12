<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { loadRepeaters, readonlyRows, type RepeaterDetails } from '../shared/repeater.ts'
import { useLocale } from './locale.ts'
import Repeater from './Repeater.vue'

const props = defineProps<{ url: string }>()
const { locale, t } = useLocale()
const data = shallowRef<RepeaterDetails | null>()
const retry = shallowRef(0)
watch([() => props.url, () => locale.value.language, retry], (_, __, cleanup) => {
  const request = new AbortController()
  cleanup(() => request.abort())
  data.value = undefined
  loadRepeaters(props.url, request.signal).then(
    result => { if (!request.signal.aborted) data.value = result },
    () => { if (!request.signal.aborted) data.value = null },
  )
}, { immediate: true })
</script>

<template>
  <button v-if="data === null" type="button" class="flint-button flint-button-secondary"
          @click="retry++">{{ t('Reload records') }}</button>
  <p v-else-if="!data" role="status">{{ t('Loading records…') }}</p>
  <template v-else>
    <Repeater v-for="group in data.repeaters" :key="group.key" prefix="preview-"
              :view="readonlyRows(group, locale.language, data.rows[group.key])" />
  </template>
</template>
