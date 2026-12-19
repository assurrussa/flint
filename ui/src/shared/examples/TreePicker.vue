<script setup lang="ts">
import { ref } from 'vue'
import { TreePicker, type TreeSource, type ChoiceValue } from '@assurrussa/flint-vue'

const sections: TreeSource = async ({ parent }) => ({
  nodes: parent === '1'
    ? [{ id: '2', parentId: '1', label: 'Travel', hasChildren: false, selectable: true }]
    : [{ id: '1', label: 'Articles', hasChildren: true, selectable: false }],
})
const section = ref<ChoiceValue>(null)
</script>

<template>
  <TreePicker id="section" v-model="section" label="Section" :source="sections" />
</template>
