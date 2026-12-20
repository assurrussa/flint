<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { clients, copyExample, examples, hasStandalonePackage, sourceFor } from '../shared/componentExamples.ts'
import Button from './Button.vue'
import { useLocale } from './locale.ts'
import Select from './Select.vue'
import Tabs from './Tabs.vue'

const previews = import.meta.glob<Component>('../shared/examples/*.vue', { eager: true, import: 'default' })
const name = defineModel<string>({ required: true })
const emit = defineEmits<{ openShell: [] }>()
const { t } = useLocale()
const generation = ref(0)
const notice = ref('')
const target = ref('panel')
const code = ref<HTMLPreElement>()
const preview = computed(() => previews['../shared/examples/' + name.value + '.vue'])
async function copy() {
  const element = code.value
  if (!element) return
  const message = await copyExample(element)
  if (element === code.value) notice.value = message
}
</script>

<template>
  <section class="flint-panel flint-section flint-examples" aria-labelledby="gallery-components">
    <header>
      <h2 id="gallery-components">{{ t('Explore components') }}</h2>
      <Select v-model="name" :aria-label="t('Select a component')" @change="notice = ''">
        <option v-for="key in examples" :key="key">{{ key }}</option>
      </Select>
    </header>
    <div class="flint-example-workspace">
      <section aria-labelledby="example-preview">
        <header>
          <h3 id="example-preview">{{ t('Live preview') }}</h3>
          <Button v-if="name !== 'Shell'" variant="secondary" icon="refresh" @click="generation++">{{ t('Reset preview') }}</Button>
        </header>
        <div class="flint-example-preview" :data-example="name">
          <Button v-if="name === 'Shell'" @click="emit('openShell')">{{ t('Preview full page') }}</Button>
          <component v-else :is="preview" :key="name + generation" />
        </div>
      </section>
      <section class="flint-example-source" :aria-label="t('Example code')">
        <Select v-if="hasStandalonePackage(name)" v-model="target" :aria-label="t('Example package')" @change="notice = ''">
          <option value="panel">{{ t('Panel SDK') }}</option>
          <option value="standalone">{{ t('Standalone components') }}</option>
        </Select>
        <Tabs v-slot="{ item }" :items="clients" default-key="Vue" :label="t('Example language')" @change="notice = ''">
          <pre :key="name + item.key + target" ref="code" tabindex="0"><code>{{ sourceFor(name, item.key, target === 'standalone') }}</code></pre>
        </Tabs>
        <footer>
          <span role="status">{{ notice && t(notice) }}</span>
          <Button variant="secondary" @click="copy">{{ t('Copy code') }}</Button>
        </footer>
      </section>
    </div>
  </section>
</template>
