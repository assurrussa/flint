<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'

import { currentAppearance, palettes } from '../shared/appearance.ts'
import { settingsDraft } from '../shared/settingsDraft.ts'
import AppearancePreview from './AppearancePreview.vue'
import { useLocale } from './locale.ts'
import ProjectAppearance from './ProjectAppearance.vue'

defineOptions({ inheritAttrs: false })
const { t } = useLocale()
const live = shallowRef(currentAppearance.getState())
onScopeDispose(currentAppearance.subscribe(() => { live.value = currentAppearance.getState() }))

const editor = computed(() => live.value.canEditProject ? settingsDraft(live.value.project) : undefined)
watch([editor, () => live.value.project], ([active, project]) => active?.receive(project), { immediate: true })
</script>

<template>
  <ProjectAppearance v-if="editor" :editor="editor" />
  <div v-else>
    <p>{{ t('Current palette is {palette}.', { palette: palettes[live.project.palette] }) }}</p>
    <AppearancePreview :project="live.project" />
  </div>
</template>
