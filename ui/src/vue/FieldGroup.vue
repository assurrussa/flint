<script setup lang="ts">
import type { FieldGroup } from '../shared/presentation.ts'
defineProps<{ group: FieldGroup }>()
</script>

<template>
  <component :is="group.collapsible ? 'details' : 'div'" class="flint-field-group"
             :hidden="!group.controls?.conflict && !group.controls?.error && group.fields.every(field => field.concealed)"
             :open="group.collapsible && (!!group.controls?.conflict || group.controls?.error || !group.collapsed) || undefined">
    <summary v-if="group.collapsible">{{ group.title }}</summary>
    <h3 v-else-if="group.title">{{ group.title }}</h3>
    <slot />
  </component>
</template>
