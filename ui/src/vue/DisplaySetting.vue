<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { designLabels, displayChoices, readDisplay, saveDisplay, watchDisplay, type Display } from '../shared/display.ts'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<ShellProps>()
const { t } = useLocale()
const prefs = ref(readDisplay(props))
onUnmounted(watchDisplay(() => { prefs.value = readDisplay(props) }))
const busy = ref(false)
const error = ref('')
watch(() => props.workspace, () => {
  prefs.value = readDisplay(props)
  error.value = ''
})
async function save(next: Display) {
  busy.value = true
  error.value = ''
  try { await saveDisplay(props, next) }
  catch (e) { error.value = e instanceof Error ? e.message : t('Could not save settings.') }
  finally { busy.value = false }
}
</script>

<template>
  <fieldset v-if="workspace?.url" class="flint-display" :disabled="busy">
    <legend>{{ t('My display') }}</legend>
    <div class="flint-display-options">
      <label v-for="(choices,k) in displayChoices" :key="k" class="flint-field">
        {{ t(designLabels[k]) }}
        <select :value="prefs[k] ?? ''" @change="save({ ...prefs, [k]: ($event.target as HTMLSelectElement).value || undefined })">
          <option value="">{{ t('Project default') }}</option>
          <option v-for="(name,key) in choices" :key="key" :value="key">{{ t(name) }}</option>
        </select>
      </label>
    </div>
    <button type="button" class="flint-color-reset" :disabled="!prefs.textSize && !prefs.density" @click="save({})">{{ t('Use project defaults') }}</button>
    <p v-if="error" role="alert" class="flint-field-error">{{ error }}</p>
  </fieldset>
</template>
