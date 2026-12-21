<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { wizardControls, type WizardProps } from '../wizard.ts'
import '../wizard.css'

const props = defineProps<WizardProps>()
const view = computed(() => wizardControls(props))
const heading = shallowRef<HTMLHeadingElement>()
watch(() => props.step, () => heading.value?.focus(), { flush: 'post' })
</script>
<template>
  <div v-if="view.current" class="flint-wizard-progress">
    <ol :aria-label="view.progress">
      <li v-for="(item, i) in view.steps" :key="item.key" :aria-current="i === view.index ? 'step' : undefined"
          :data-done="i < view.index || undefined">
        <span aria-hidden="true">{{ i < view.index ? '✓' : i + 1 }}</span><strong>{{ item.title }}</strong>
      </li>
    </ol>
    <h2 ref="heading" tabindex="-1">{{ view.current.title }}<small>{{ view.index + 1 }} / {{ view.steps.length }}</small></h2>
  </div>
</template>
