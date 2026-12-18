<script setup lang="ts">
import type { FieldGroup } from '../shared/presentation.ts'
import { panelURL } from '../shared/panelPath.ts'
import type { FormEditor } from '../shared/repeater.ts'
import SectionConflict from './SectionConflict.vue'
import { useLocale } from './locale.ts'

defineProps<{ controls: NonNullable<FieldGroup['controls']>, title: string, editor: FormEditor }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-section-actions" :data-section-key="controls.key">
    <SectionConflict v-if="controls.conflict" :rows="controls.conflict" :busy="controls.busy"
                     @resolve="editor.resolveSection(controls.key, $event)" />
    <template v-else>
      <p v-if="controls.error && controls.message" role="alert" class="flint-alert" tabindex="-1" data-validation-summary>
        {{ t(controls.message) }} <a v-if="controls.ssoUnavailable" data-flint-exit :href="panelURL('/login')">{{ t('Sign in again') }}</a>
      </p>
      <div class="flint-actions">
        <span role="status">{{ controls.saving ? t('Saving section…') : !controls.error && controls.message ? t(controls.message) : '' }}</span>
        <button type="button" class="flint-button flint-button-secondary" :disabled="controls.busy || !controls.dirty"
                @click="editor.saveSection(controls.key)">{{ t('Save {title}', { title }) }}</button>
      </div>
    </template>
  </div>
</template>
