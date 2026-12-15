<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChoicePicker, Shell, type ChoiceValue, type ShellProps } from '@assurrussa/flint-vue'
import { resolveInstructors } from './instructors'

const props = defineProps<ShellProps & { instructorsURL: string }>()
const selected = ref<ChoiceValue>(['1'])
const resolve = computed(() => resolveInstructors(props.instructorsURL))
</script>

<template>
  <Shell v-bind="props" title="Training planner">
    <h1>Training planner</h1>
    <label for="shortlist">Shortlist</label>
    <ChoicePicker id="shortlist" label="Shortlist" multiple :max-items="2" :source="instructorsURL"
      :resolve="resolve" v-model="selected" />
  </Shell>
</template>
