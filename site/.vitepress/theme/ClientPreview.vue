<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData, withBase } from 'vitepress'

const props = defineProps({ gallery: Boolean })
const client = ref('react')
const { isDark } = useData()
const demo = computed(() => withBase('/demo/' + client.value + (props.gallery ? '/gallery/' : '/')))
const frame = ref(null)
let observer
function syncTheme() {
  const html = frame.value?.contentDocument?.documentElement
  if (!html) return
  if (props.gallery) html.dataset.inline = ''
  html.dataset[props.gallery ? 'themeMode' : 'theme'] = isDark.value ? 'dark' : 'light'
}
function resize() {
  syncTheme()
  observer?.disconnect()
  const main = frame.value?.contentDocument?.querySelector('main')
  if (!main) return
  observer = new ResizeObserver(() => {
    if (frame.value) frame.value.style.height = Math.min(props.gallery ? 720 : 470, main.scrollHeight + 2) + 'px'
  })
  observer.observe(main)
}
onMounted(resize)
watch(isDark, syncTheme)
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <section class="draft-demo" :class="{ 'component-demo': gallery }"
    :aria-label="gallery ? 'Interactive components' : 'Interactive form and grid'">
    <div class="demo-heading">
      <a v-if="gallery" :href="demo + 'index.html'" target="_blank" rel="noopener">Open full gallery ↗</a>
      <strong v-else>Try it here</strong>
      <div class="switcher" role="group" aria-label="Example client">
        <button type="button" :aria-pressed="client === 'react'" @click="client = 'react'">React</button>
        <button type="button" :aria-pressed="client === 'vue'" @click="client = 'vue'">Vue</button>
      </div>
    </div>
    <iframe :key="client" ref="frame" :src="demo + (gallery ? 'inline.html' : 'index.html')" :title="gallery ? 'Flint component gallery' : 'Post drafts'"
      loading="lazy" @load="resize" />
    <p v-if="gallery">Changes stay in this preview. Switching clients resets all examples.</p>
    <p v-else>
      <a :href="'#' + client">View {{ client === 'vue' ? 'Vue' : 'React' }} code</a>
      Reloading or switching clients clears your drafts.
    </p>
  </section>
</template>
