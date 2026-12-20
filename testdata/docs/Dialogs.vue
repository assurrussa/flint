<script setup lang="ts">
import { ref } from 'vue'
import { Drawer, Modal } from '@assurrussa/flint-vue'

const open = ref(false)
const drawer = ref(false)
const removed = ref(false)
const mounted = ref(true)
const note = ref('')
const list = ref<HTMLButtonElement>()
</script>

<template>
  <template v-if="!removed">
    <button @click="drawer = false; open = true">Modal</button>
    <button @click="drawer = true; open = true">Drawer</button>
  </template>
  <button ref="list">Return to list</button>
  <component :is="drawer ? Drawer : Modal" v-if="mounted" :open="open" title="Edit" @close="open = false"
    :focus-fallback="() => removed ? list : null">
    <input aria-label="Note" v-model="note" />
    <button @click="removed = true">Remove opener</button>
    <button @click="mounted = false">Unmount</button>
  </component>
</template>
