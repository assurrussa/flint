<script setup lang="ts">
import type { MarkdownInline } from '../shared/markdown.ts'

defineOptions({ name: 'MarkdownInlineNodes' })
defineProps<{ nodes: readonly MarkdownInline[] }>()
</script>

<template>
  <template v-for="(node, idx) in nodes" :key="idx">
    <template v-if="node.type === 'text'">{{ node.text }}</template>
    <code v-else-if="node.type === 'code'">{{ node.text }}</code>
    <strong v-else-if="node.type === 'strong'"><MarkdownInlineNodes :nodes="node.children" /></strong>
    <em v-else-if="node.type === 'em'"><MarkdownInlineNodes :nodes="node.children" /></em>
    <a v-else-if="node.type === 'link'" :href="node.href" target="_blank" rel="noopener noreferrer">{{ node.text }}</a>
  </template>
</template>
