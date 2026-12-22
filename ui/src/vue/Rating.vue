<script setup lang="ts">
import { computed } from 'vue'
import { moveStar, rate, starCount, type RatingProps } from '../shared/rating.ts'
import '../shared/inlineSection.css'
import { useLocale } from './locale.ts'

const props = defineProps<RatingProps>()
const emit = defineEmits<{ change: [value: string] }>()
const { locale, t } = useLocale()
const max = computed(() => starCount(props.stars))
const selected = computed(() => Number(props.value) || 0)
let pending = false
async function select(value: number, event: MouseEvent) {
  if (pending) return
  pending = true
  try {
    if (await rate(props, value, event.currentTarget as HTMLButtonElement, locale.value.language)) emit('change', String(value))
  } finally {
    pending = false
  }
}
</script>

<template>
  <div :id="id" class="flint-rating" role="radiogroup" :aria-label="label" :aria-invalid="!!errorId"
       :aria-describedby="errorId" @keydown="moveStar">
    <button v-for="n in max" :key="n" type="button" role="radio" :aria-checked="selected === n" :disabled="disabled"
            :tabindex="(selected || 1) === n ? 0 : -1" :aria-label="t('{value} out of {max}', { value: n, max })"
            :data-filled="n <= selected || undefined" @click="select(n, $event)">★</button>
    <span aria-hidden="true">{{ selected || '—' }} / {{ max }}</span>
  </div>
</template>
