<script setup lang="ts">
import { backgroundIntensity, fills, selectBackground, type Fill, type PreviewMode, type ProjectAppearance, type ProjectEditor } from '../shared/appearance.ts'
import { surfaces } from '../shared/display.ts'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const props = defineProps<{ draft: ProjectAppearance, editor: ProjectEditor, mode: PreviewMode }>()
const stops = ['start', 'end'] as const
</script>

<template>
  <div class="flint-surface-options">
    <div v-for="(label,area) in surfaces" :key="area" class="flint-surface-control">
      <label class="flint-field">{{ t(label) }}
        <select :value="draft.design?.[mode]?.[area]?.fill ?? 'palette'"
                @change="editor.setSurface(mode, area, selectBackground(props.draft, mode, ($event.target as HTMLSelectElement).value as Fill, area))">
          <option v-for="(name,k) in fills" :key="k" :value="k">{{ t(name) }}</option>
        </select>
      </label>
      <template v-for="value in [draft.design?.[mode]?.[area]]" :key="area">
        <div v-if="value && value.fill !== 'palette'" class="flint-surface-stops">
          <template v-for="stop in stops" :key="stop">
            <input v-if="stop === 'start' || value.fill === 'gradient'" type="color" :value="value[stop]"
              :aria-label="t(label) + ' · ' + t(stop === 'start' ? 'Start color' : 'End color')"
              @input="editor.setSurface(mode, area, { ...value, [stop]: ($event.target as HTMLInputElement).value.toUpperCase() })" />
          </template>
          <input type="range" min="0" max="100" :value="backgroundIntensity(value, mode)" :aria-label="t(label) + ' · ' + t('Intensity')"
              :aria-valuetext="backgroundIntensity(value, mode) + '%'"
              @input="editor.setSurface(mode, area, { ...value, intensity: ($event.target as HTMLInputElement).valueAsNumber })" />
          <span>{{ backgroundIntensity(value, mode) }}%</span>
        </div>
      </template>
    </div>
  </div>
</template>
