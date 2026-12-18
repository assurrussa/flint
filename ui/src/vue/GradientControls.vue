<script setup lang="ts">
import { computed, useId } from 'vue'

import { appearanceStyle, type PreviewMode, type ProjectAppearance, type ProjectEditor } from '../shared/appearance.ts'
import { gradientControls, gradientSpeeds, selectSpeed, type GradientSpeed } from '../shared/buttonGradients.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const id = useId()
const props = defineProps<{ draft: ProjectAppearance, editor: ProjectEditor, mode: PreviewMode }>()
const controls = computed(() => gradientControls(props.draft))
const style = computed(() => appearanceStyle(props.draft))

function changeSpeed(next: GradientSpeed) {
  if (next !== controls.value.speed) props.editor.set(selectSpeed(props.draft, next))
}
</script>

<template>
  <div class="flint-gradients">
    <div class="flint-gradient-heading">
      <span class="flint-gradient-icon" aria-hidden="true"><Icon name="filters" /></span>
      <h3>{{ t('Button gradient animation') }}</h3>
      <button type="button" class="flint-gradient-switch" role="switch" :aria-checked="controls.animated"
              @click="changeSpeed(controls.animated ? 'static' : 'slow')">
        {{ t('Animate gradient') }}<span aria-hidden="true" />
      </button>
    </div>
    <div class="flint-gradient-presets" role="group" :aria-labelledby="id + '-presets'" :data-animated="controls.animated">
      <p :id="id + '-presets'">{{ t('Gradient presets') }}</p>
      <button v-for="choice in controls.choices" :key="choice.name" type="button"
              :aria-pressed="choice.selected" @click="editor.set(choice.patch)">
        <span aria-hidden="true" :style="{ backgroundImage: choice.backgroundImage, animationDuration: style['--flint-gradient-duration'] }" />
        {{ choice.name }}<Icon v-if="choice.selected" name="check" />
      </button>
    </div>
    <div class="flint-gradient-examples">
      <div>
        <p :id="id + '-speed'">{{ t('Animation speed') }}</p>
        <div class="flint-gradient-speed" role="group" :aria-labelledby="id + '-speed'">
          <button v-for="(label, key) in gradientSpeeds" :key="key" type="button"
                  :aria-pressed="controls.speed === key" @click="changeSpeed(key)">
            {{ t(label) }}
          </button>
        </div>
      </div>
      <div class="flint-gradient-sample" :data-palette="draft.palette" :data-theme-mode="mode" :style="style">
        <span class="flint-button"><Icon name="check" />{{ t('Sample button') }}</span>
        <span class="flint-button flint-button-secondary">{{ t('Cancel') }}</span>
      </div>
    </div>
  </div>
</template>
