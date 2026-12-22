<script setup>
import ManualSearch from './ManualSearch.vue'
import DefaultTheme from 'vitepress/theme-without-fonts'
import { onContentUpdated, useData, withBase } from 'vitepress'
import { computed, onMounted, ref, watch } from 'vue'

const { Layout } = DefaultTheme
const { page, frontmatter, theme, lang } = useData()
const { manual } = theme.value
const isRu = computed(() => (lang.value || '').startsWith('ru'))
const feedback = ref('')
const symbols = ref([])
function refreshSymbols() {
  symbols.value = page.value.relativePath.startsWith('reference/')
    ? Array.from(document.querySelectorAll('.vp-doc h3[id]'), heading => ({ id: heading.id, name: heading.textContent.trim() }))
    : []
}
function jump(event) {
  const id = event.target.value
  if (!id) return
  location.hash = id
  document.getElementById(id)?.focus({ preventScroll: true })
  event.target.value = ''
}
onMounted(refreshSymbols)
onContentUpdated(refreshSymbols)
const edition = computed(() => manual.versions.find(version => version.key === manual.channel))
watch(() => page.value.relativePath, () => { feedback.value = '' })

function changeVersion(event) {
  const base = manual.versions.find(version => version.key === event.target.value).base
  const path = page.value.relativePath.replace(/(?:index)?\.md$/, '')
  // Later editions can contain guides that didn't exist in the snapshot.
  const fallback = base + (isRu.value ? 'ru/docs/' : 'docs/')
  fetch(base + 'manual.json')
    .then(response => response.json())
    .then(({ pages, ruPages = [] }) => {
      const known = new Set([...pages, ...ruPages])
      const same = !path || known.has('/' + path)
      location.assign(same ? base + path + location.hash : fallback)
    })
    .catch(() => location.assign(fallback))
}

async function copyPage() {
  const raw = frontmatter.value.raw
  feedback.value = isRu.value ? 'Копирование…' : 'Copying…'
  try {
    const response = await fetch(withBase(raw))
    if (!response.ok) throw new Error()
    const body = await response.text()
    if (raw !== frontmatter.value.raw) return
    await navigator.clipboard.writeText(body)
    feedback.value = isRu.value ? 'Скопировано' : 'Copied'
  } catch {
    feedback.value = isRu.value ? 'Откройте Markdown для копирования' : 'Open Markdown to copy manually'
  }
}
</script>

<template>
  <Layout>
    <template #nav-bar-content-before>
      <label class="edition">
        <select :value="manual.channel" :aria-label="isRu ? 'Версия документации' : 'Documentation version'" @change="changeVersion">
          <option v-for="version in manual.versions" :key="version.key" :value="version.key">{{ version.title }}</option>
        </select>
      </label>
      <ManualSearch />
    </template>
    <template #nav-screen-content-before>
      <label class="edition mobile-edition">
        {{ isRu ? 'Версия документации' : 'Documentation version' }}
        <select :value="manual.channel" :aria-label="isRu ? 'Мобильный выбор версии документации' : 'Mobile documentation version'" @change="changeVersion">
          <option v-for="version in manual.versions" :key="version.key" :value="version.key">{{ version.title }}</option>
        </select>
      </label>
    </template>
    <template #doc-before>
      <p v-if="manual.channel !== 'main'" class="snapshot-note">
        {{ edition.title }} covers Flint <code>{{ manual.shortVersion }}</code>. This snapshot stays fixed.
      </p>
      <nav class="article-tools" :aria-label="isRu ? 'Инструменты страницы' : 'Page tools'" v-if="frontmatter.raw">
        <a :href="frontmatter.source">{{ isRu ? 'Исходник' : 'Source' }}</a>
        <a :href="withBase(frontmatter.raw)" target="_blank" rel="noopener" data-full-reload>Markdown</a>
        <button type="button" class="copy-page" @click="copyPage">
          <svg aria-hidden="true" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8">
            <rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 5V4a1 1 0 0 0-1-1H4a1 1 0 0 0-1 1v11a1 1 0 0 0 1 1h1"/>
          </svg>
          {{ isRu ? 'Копировать для AI' : 'Copy for AI' }}
        </button>
        <span role="status">{{ feedback }}</span>
      </nav>
      <label class="symbols" v-if="symbols.length">
        {{ isRu ? 'Перейти к символу' : 'Jump to a symbol' }}
        <select :aria-label="isRu ? 'Перейти к символу' : 'Jump to a symbol'" @change="jump">
          <option value="">{{ symbols.length }} {{ isRu ? 'определений' : 'definitions' }}</option>
          <option v-for="item in symbols" :value="item.id" :key="item.id">{{ item.name }}</option>
        </select>
      </label>
    </template>
    <template #sidebar-nav-after>
      <div class="manual-links">
        <a :href="withBase('/llms.txt')" target="_blank" rel="noopener">llms.txt</a>
        <a :href="withBase('/llms-full.txt')" target="_blank" rel="noopener">{{ isRu ? 'Полный Markdown' : 'Full Markdown' }}</a>
      </div>
    </template>
  </Layout>
</template>
