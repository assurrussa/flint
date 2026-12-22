<script setup lang="ts">
import type { FieldGroup } from '../shared/presentation.ts'
import type { FormEditor } from '../shared/repeater.ts'
import InlineSection from './InlineSection.vue'
defineProps<{ group: FieldGroup, editor?: FormEditor }>()
</script>

<template>
  <InlineSection v-if="group.inline && editor && group.controls && !group.fields.every(field => field.concealed)"
                 :title="group.title ?? ''" :fields="group.fields.filter(field => !field.concealed)"
                 :section="group.controls.section" :dirty="group.controls.dirty" :busy="group.controls.busy"
                 :saving="group.controls.saving" :conflict="!!group.controls.conflict" :failed="group.controls.error"
                 @cancel="editor.cancelSection(group.controls!.key)" @save="editor.saveSection(group.controls!.key)"
                 @change="editor.set">
    <slot />
  </InlineSection>
  <component v-else :is="group.collapsible ? 'details' : 'div'" class="flint-field-group"
             :hidden="!group.controls?.conflict && !group.controls?.error && group.fields.every(field => field.concealed)"
             :open="group.collapsible && (!!group.controls?.conflict || group.controls?.error || !group.collapsed) || undefined">
    <summary v-if="group.collapsible" :data-flint-tooltip="group.tooltip">{{ group.title }}</summary>
    <h3 v-else-if="group.title" :data-flint-tooltip="group.tooltip" :tabindex="group.tooltip ? 0 : undefined">{{ group.title }}</h3>
    <slot />
  </component>
</template>
