<script setup lang="ts">
defineOptions({ inheritAttrs: false })
const checked = defineModel<boolean>()
</script>

<template>
  <label class="flint-checkbox"><input v-bind="$attrs" v-model="checked" type="checkbox" /><slot /></label>
</template>
