<script setup lang="ts">
import { ref } from 'vue'
import { JSONRepeaterField, type Field } from '@assurrussa/flint-vue'

const field: Field = {
  key: 'items', label: 'Items', kind: 'json_repeater',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
  jsonRepeater: {
    reorderable: true,
    fields: [{
      key: 'name', label: 'Name', kind: 'text',
      read: true, create: true, update: true, nullable: false, required: true, filter: false,
    }],
  },
}
const items = ref([{ name: 'Starter kit' }])
</script>

<template>
  <JSONRepeaterField id="items" :field="field" v-model="items" :disabled="false" />
</template>
