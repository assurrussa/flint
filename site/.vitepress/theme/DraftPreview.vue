<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData, withBase } from 'vitepress'

const client = ref('react')
const { isDark } = useData()
const url = computed(() => withBase('/demo/' + client.value + '/index.html'))
const frame = ref(null)
let observer
function syncTheme() {
  const html = frame.value?.contentDocument?.documentElement
  if (html) html.dataset.theme = isDark.value ? 'dark' : 'light'
}
function resize() {
  syncTheme()
  observer?.disconnect()
  const main = frame.value?.contentDocument?.querySelector('main')
  if (!main) return
  observer = new ResizeObserver(() => {
    if (frame.value) frame.value.style.height = Math.min(470, main.scrollHeight + 2) + 'px'
  })
  observer.observe(main)
}
onMounted(resize)
watch(isDark, syncTheme)
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <section class="draft-demo" aria-label="Interactive form and grid">
    <div class="demo-heading">
      <strong>Try it here</strong>
      <div class="switcher" role="group" aria-label="Example client">
        <button type="button" :aria-pressed="client === 'react'" @click="client = 'react'">React</button>
        <button type="button" :aria-pressed="client === 'vue'" @click="client = 'vue'">Vue</button>
      </div>
    </div>
    <iframe :key="client" ref="frame" :src="url" title="Post drafts" loading="lazy" @load="resize" />
    <p>
      <a :href="'#' + client">View {{ client === 'vue' ? 'Vue' : 'React' }} code</a>
      Reloading or switching clients clears your drafts.
    </p>
  </section>
</template>
