<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { clients, copyExample, examples, hasStandalonePackage, loadExamples, sourceFor } from '../shared/componentExamples.ts'
import ButtonExample from '../shared/examples/Button.vue'
import Button from './Button.vue'
import { useLocale } from './locale.ts'
import Select from './Select.vue'
import Tabs from './Tabs.vue'

const name = defineModel<string>({ required: true })
const emit = defineEmits<{ openShell: [] }>()
const { t } = useLocale()
const generation = ref(0)
const notice = ref('')
const target = ref('panel')
const language = ref('Vue')
const code = ref<HTMLPreElement>()
const catalog = shallowRef<typeof import('./exampleCatalog.ts')>()
const failed = ref(false)
watch(name, (selected, _, cleanup) => {
  if (catalog.value || failed.value) return
  const cancel = loadExamples(selected, () => {
    void import('./exampleCatalog.ts').then(value => { catalog.value = value }, () => { failed.value = true })
  })
  if (cancel) cleanup(cancel)
}, { immediate: true })
const preview = computed(() => name.value === 'Button' ? ButtonExample : catalog.value?.previews['../shared/examples/' + name.value + '.vue'])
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
    <p v-if="!preview" role="status">{{ t(failed ? 'Could not load the examples. Reload the page.' : 'Loading…') }}</p>
    <div v-else class="flint-example-workspace">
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
        <Tabs v-slot="{ item }" v-model="language" :items="clients" :label="t('Example language')" @change="notice = ''">
          <pre :key="name + item.key + target" ref="code" tabindex="0"><code>{{ sourceFor(name, item.key, target === 'standalone', catalog?.sources) }}</code></pre>
        </Tabs>
        <footer>
          <span role="status">{{ notice && t(notice) }}</span>
          <Button variant="secondary" @click="copy">{{ t('Copy code') }}</Button>
        </footer>
      </section>
    </div>
  </section>
</template>
