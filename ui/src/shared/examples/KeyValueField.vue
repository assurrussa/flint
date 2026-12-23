<script setup lang="ts">
import { ref } from 'vue'
import { KeyValueField, type Field } from '@assurrussa/flint-vue'

const field: Field = {
  key: 'meta', label: 'Metadata', kind: 'keyvalue',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
}
const meta = ref<Record<string, string>>({ region: 'eu-central' })
</script>

<template>
  <KeyValueField id="meta" :field="field" v-model="meta" :disabled="false" />
</template>
