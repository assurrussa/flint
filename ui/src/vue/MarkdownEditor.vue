<script setup lang="ts">
import { computed, ref } from 'vue'
import { applyMarkdownCommand, parseMarkdown } from '../shared/markdown.ts'
import { useLocale } from './locale.ts'
import MarkdownInlineNodes from './MarkdownInlineNodes.vue'
import '../shared/extraFields.css'

const props = defineProps<{
  id: string
  modelValue: string
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { t } = useLocale()
const mode = ref<'write' | 'split' | 'preview'>('write')
const areaRef = ref<HTMLTextAreaElement | null>(null)
const blocks = computed(() => mode.value === 'write' ? [] : parseMarkdown(props.modelValue))

function runCommand(cmd: 'bold' | 'italic' | 'code' | 'heading' | 'list' | 'link') {
  const el = areaRef.value
  const start = el?.selectionStart ?? props.modelValue.length
  const end = el?.selectionEnd ?? props.modelValue.length
  const next = applyMarkdownCommand(props.modelValue, start, end, cmd)
  emit('update:modelValue', next.value)
  requestAnimationFrame(() => {
    el?.focus()
    el?.setSelectionRange(next.start, next.end)
  })
}
</script>

<template>
  <div class="flint-md-editor">
    <div class="flint-md-toolbar">
      <div class="flint-md-tools">
        <button type="button" class="flint-md-btn" :aria-label="t('Bold')" :title="t('Bold')" :disabled="disabled || mode === 'preview'" @click="runCommand('bold')">B</button>
        <button type="button" class="flint-md-btn" :aria-label="t('Italic')" :title="t('Italic')" :disabled="disabled || mode === 'preview'" @click="runCommand('italic')">I</button>
        <button type="button" class="flint-md-btn" :aria-label="t('Heading')" :title="t('Heading')" :disabled="disabled || mode === 'preview'" @click="runCommand('heading')">H2</button>
        <button type="button" class="flint-md-btn" :aria-label="t('List')" :title="t('List')" :disabled="disabled || mode === 'preview'" @click="runCommand('list')">•</button>
        <button type="button" class="flint-md-btn" :aria-label="t('Code')" :title="t('Code')" :disabled="disabled || mode === 'preview'" @click="runCommand('code')">&lt;/&gt;</button>
        <button type="button" class="flint-md-btn" :aria-label="t('Link')" :title="t('Link')" :disabled="disabled || mode === 'preview'" @click="runCommand('link')">{{ t('Link') }}</button>
      </div>
      <div class="flint-md-modes" role="group" :aria-label="t('Preview mode')">
        <button v-for="item in (['write', 'split', 'preview'] as const)" :key="item" type="button" class="flint-md-btn"
                :aria-pressed="mode === item" @click="mode = item">
          {{ t(item === 'write' ? 'Write' : item === 'split' ? 'Split' : 'Preview') }}
        </button>
      </div>
    </div>
    <div class="flint-md-body" :data-mode="mode">
      <textarea v-if="mode !== 'preview'" :id="id" ref="areaRef" class="flint-md-textarea" :disabled="disabled"
                :required="required" :aria-invalid="errorId ? true : undefined"
                :aria-describedby="errorId" :placeholder="placeholder" :value="modelValue"
                @input="emit('update:modelValue', ($event.currentTarget as HTMLTextAreaElement).value)" />
      <div v-if="mode !== 'write'" class="flint-md-preview" :aria-label="t('Preview')">
        <p v-if="!blocks.length">{{ t('Nothing to preview.') }}</p>
        <template v-for="(block, idx) in blocks" :key="idx">
          <component :is="'h' + block.level" v-if="block.type === 'heading'"><MarkdownInlineNodes :nodes="block.children" /></component>
          <p v-else-if="block.type === 'paragraph'"><MarkdownInlineNodes :nodes="block.children" /></p>
          <blockquote v-else-if="block.type === 'blockquote'"><MarkdownInlineNodes :nodes="block.children" /></blockquote>
          <pre v-else-if="block.type === 'code'"><code>{{ block.code }}</code></pre>
          <hr v-else-if="block.type === 'hr'">
          <component :is="block.ordered ? 'ol' : 'ul'" v-else-if="block.type === 'list'">
            <li v-for="(item, i) in block.items" :key="i"><MarkdownInlineNodes :nodes="item" /></li>
          </component>
        </template>
      </div>
    </div>
  </div>
</template>
