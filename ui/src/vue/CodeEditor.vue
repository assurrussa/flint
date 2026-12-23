<script setup lang="ts">
import { computed, ref } from 'vue'
import { insertCodeTab, tokenizeCode } from '../shared/code.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const props = withDefaults(defineProps<{
  id: string
  modelValue: string
  language?: string
  lineNumbers?: boolean
  rows?: number
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
}>(), {
  language: '',
  lineNumbers: true,
  rows: 8,
})
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { t } = useLocale()
const copied = ref(false)
const highlight = ref(false)
const gutterRef = ref<HTMLDivElement | null>(null)
let tabReleased = false
const lineCount = computed(() => Math.max(props.rows, props.modelValue.split('\n').length))
const tokenized = computed(() => highlight.value ? tokenizeCode(props.modelValue, props.language) : [])

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    tabReleased = true
    return
  }
  if (event.key !== 'Tab') {
    tabReleased = false
    return
  }
  if (props.disabled || tabReleased || event.shiftKey || event.ctrlKey || event.metaKey || event.altKey) {
    tabReleased = false
    return
  }
  event.preventDefault()
  const el = event.currentTarget as HTMLTextAreaElement
  const next = insertCodeTab(props.modelValue, el.selectionStart, el.selectionEnd)
  emit('update:modelValue', next.value)
  requestAnimationFrame(() => el.setSelectionRange(next.cursor, next.cursor))
}

function syncScroll(event: Event) {
  if (gutterRef.value) {
    gutterRef.value.scrollTop = (event.currentTarget as HTMLTextAreaElement).scrollTop
  }
}

async function copy() {
  try {
    await navigator.clipboard.writeText(props.modelValue)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1500)
  } catch {}
}
</script>

<template>
  <div class="flint-code-editor">
    <div class="flint-code-header">
      <span>{{ language ? language.toUpperCase() : 'TEXT' }}</span>
      <div>
        <button type="button" class="flint-md-btn" :aria-pressed="highlight" @click="highlight = !highlight">
          {{ t('Highlight') }}
        </button>
        <button type="button" class="flint-md-btn" @click="copy">
          {{ copied ? t('Copied') : t('Copy') }}
        </button>
      </div>
    </div>
    <div class="flint-code-stage">
      <div v-if="lineNumbers" ref="gutterRef" class="flint-code-gutter" aria-hidden="true">
        <div v-for="n in lineCount" :key="n">{{ n }}</div>
      </div>
      <textarea :id="id" class="flint-code-textarea" :rows="rows" spellcheck="false"
                :disabled="disabled" :required="required" :aria-invalid="errorId ? true : undefined"
                :aria-describedby="errorId"
                :placeholder="placeholder" :value="modelValue" @keydown="onKeyDown"
                @blur="tabReleased = false" @scroll="syncScroll"
                @input="emit('update:modelValue', ($event.currentTarget as HTMLTextAreaElement).value)" />
    </div>
    <pre v-if="highlight" class="flint-code-preview"><code><div v-for="(line, lineIdx) in tokenized" :key="lineIdx"><template v-if="line.length"><span v-for="(tok, i) in line" :key="i" :class="tok.kind === 'plain' ? undefined : `flint-tok-${tok.kind}`">{{ tok.text }}</span></template><template v-else>{{ '\n' }}</template></div></code></pre>
  </div>
</template>
