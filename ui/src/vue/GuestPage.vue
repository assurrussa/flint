<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { mountGuestContent } from '../shared/guest.ts'

const outlet = ref<HTMLElement>()
onMounted(() => {
  if (outlet.value) mountGuestContent(outlet.value)
})
</script>

<template>
  <div ref="outlet" class="flint-guest-outlet"></div>
</template>
