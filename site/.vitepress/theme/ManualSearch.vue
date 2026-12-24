<script setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useData, withBase } from 'vitepress'
import { search } from '../../search.mjs'

const { lang } = useData()
const isRu = computed(() => (lang.value || '').startsWith('ru'))
const indexPath = computed(() => isRu.value ? '/search-ru.json' : '/search.json')
const ready = ref(false)
const dialog = ref()
const field = ref()
const query = ref('')
const index = shallowRef()
const loadedPath = ref('')
const failed = ref(false)
const hits = computed(() => search(index.value || [], query.value))
const message = computed(() => {
  if (failed.value) return isRu.value ? 'Не удалось загрузить индекс поиска.' : 'The search index could not load.'
  if (!index.value) return isRu.value ? 'Загрузка индекса…' : 'Loading the index…'
  if (!query.value.trim()) {
    return isRu.value
      ? 'Ищите по теме, вопросу или символу, например «flint.RenderForm».'
      : 'Search by topic, question or symbol, such as “flint.RenderForm”.'
  }
  if (!hits.value.length) return isRu.value ? 'Совпадений нет. Попробуйте более короткий запрос или имя функции.' : 'No matches. Try a shorter search or a function name.'
  if (isRu.value) return 'Найдено результатов: ' + hits.value.length
  return 'Showing ' + hits.value.length + (hits.value.length === 1 ? ' result' : ' results')
})

function highlight(text, words) {
  const lower = text.toLowerCase()
  const term = [query.value.trim().toLowerCase(), ...words].find(word => lower.includes(word))
  if (!term) return [text]
  const at = lower.indexOf(term)
  return [text.slice(0, at), text.slice(at, at + term.length), text.slice(at + term.length)]
}

async function load() {
  failed.value = false
  const path = indexPath.value
  try {
    const response = await fetch(withBase(path))
    if (!response.ok) throw new Error()
    index.value = await response.json()
    loadedPath.value = path
  } catch {
    failed.value = true
  }
}

watch(indexPath, next => {
  if (loadedPath.value && loadedPath.value !== next) {
    index.value = undefined
    loadedPath.value = ''
  }
})

function open() {
  if (dialog.value.open) return
  dialog.value.showModal()
  dialog.value.scrollTop = 0
  field.value.select()
  if (!index.value || loadedPath.value !== indexPath.value) load()
}

function shortcut(event) {
  const target = event.target
  if (event.isComposing || event.defaultPrevented || target.isContentEditable || target.matches('input, textarea, select')) return
  if ((event.key === 'k' && (event.ctrlKey || event.metaKey)) || event.key === '/') {
    event.preventDefault()
    open()
  }
}

function move(event, step) {
  const links = [...dialog.value.querySelectorAll('a')]
  const position = event.target === field.value ? -1 : links.indexOf(event.target)
  if (!links.length || (position === -1 && event.target !== field.value)) return
  event.preventDefault()
  const next = position + step
  if (next < 0 || next === links.length) field.value.focus()
  else links[next].focus()
}

onMounted(() => {
  window.addEventListener('keydown', shortcut)
  ready.value = true
})
onBeforeUnmount(() => window.removeEventListener('keydown', shortcut))
</script>

<template>
  <button type="button" class="manual-trigger" :disabled="!ready" :aria-label="isRu ? 'Поиск по документации' : 'Search documentation'" aria-haspopup="dialog" @click="open">
    <span class="vpi-search" aria-hidden="true"></span>
    <span>{{ isRu ? 'Поиск' : 'Search' }}</span><kbd aria-hidden="true">/</kbd>
  </button>
  <dialog ref="dialog" :aria-label="isRu ? 'Поиск по документации' : 'Search documentation'" class="manual-search" @click.self="dialog.close()" @keydown.esc.prevent="dialog.close()"
    @keydown.down="move($event, 1)" @keydown.up="move($event, -1)">
    <div class="search-body">
      <div class="search-line">
        <span class="vpi-search" aria-hidden="true"></span>
        <input type="search" autofocus ref="field" v-model="query" @input="dialog.scrollTop = 0" :aria-label="isRu ? 'Поиск по руководству' : 'Search the manual'"
          :placeholder="isRu ? 'Поиск по руководству' : 'Search the manual'" autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="240"
          @keydown.enter.prevent="dialog.querySelector('a')?.click()">
        <button type="button" @click="dialog.close()">{{ isRu ? 'Закрыть' : 'Close' }}</button>
      </div>
      <p role="status">{{ message }}</p>
      <button v-if="failed" class="retry" type="button" @click="load">{{ isRu ? 'Повторить' : 'Retry' }}</button>
      <ul v-if="hits.length" :aria-label="isRu ? 'Результаты поиска' : 'Search results'">
        <li v-for="hit in hits" :key="hit.url">
          <a class="result" :href="withBase(hit.url)" @click="dialog.close()">
            <small v-if="hit.group">{{ hit.group }}</small>
            <strong>
              <template v-for="(part, i) in highlight(hit.title, hit.words)" :key="i"><mark v-if="i === 1">{{ part }}</mark><template v-else>{{ part }}</template></template>
            </strong>
            <span v-if="hit.excerpt">
              <template v-for="(part, i) in highlight(hit.excerpt, hit.words)" :key="i"><mark v-if="i === 1">{{ part }}</mark><template v-else>{{ part }}</template></template>
            </span>
          </a>
        </li>
      </ul>
    </div>
  </dialog>
</template>

<style scoped>
.manual-trigger, .search-line {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--vp-c-text-2);
}
.manual-trigger {
  min-width: 42px;
  min-height: 42px;
  justify-content: center;
  font-size: 18px;
}
.manual-trigger :not(:first-child) { display: none; }
@media (min-width: 768px) {
  .manual-trigger {
    background-color: var(--vp-c-bg-alt);
    border: 1px solid var(--vp-c-divider);
    border-radius: 9px;
    font-size: 14px;
    padding: 0 12px;
    margin-inline-end: auto;
  }
  .manual-trigger :not(:first-child) { display: inline; }
  kbd { padding: 0 6px; border-radius: 5px; border: 1px solid var(--vp-c-divider); font: inherit; }
}
.manual-trigger:hover, .search-line button:hover, .retry { color: var(--vp-c-brand-1); }
:global(html:has(.manual-search[open])) { overflow: hidden; }
.manual-search {
  margin: min(8vh, 64px) auto 0;
  padding: 0;
  max-width: min(93vw, 736px);
  width: 100%;
  max-height: 84dvh;
  white-space: normal;
  text-align: left;
  line-height: 1.5;
  color: var(--vp-c-text-1);
  background: var(--vp-c-bg);
  border: 1px solid var(--vp-c-divider);
  border-radius: 16px;
  box-shadow: 0 12px 54px #14051520;
  overscroll-behavior: contain;
}
.manual-search::backdrop { background: #10091399; }
.search-body { padding: 0 16px 14px; }
.search-line {
  position: sticky;
  z-index: 1;
  top: 0;
  background: var(--vp-c-bg);
  border-bottom: 1px solid var(--vp-c-divider);
  padding: 10px 0;
  gap: 12px;
}
input { flex: 1; min-width: 0; font-size: 16px; color: var(--vp-c-text-1); line-height: 38px; padding-inline: 4px; }
input::placeholder { color: var(--vp-c-text-2); }
input:focus-visible { outline: 2px solid var(--vp-c-brand-1); outline-offset: 2px; border-radius: 4px; }
.search-line:focus-within { border-bottom-color: var(--vp-c-brand-1); }
.search-line button, .retry { min-height: 42px; font-size: 14px; font-weight: 600; }
p, small { font-size: 13px; color: var(--vp-c-text-2); }
p { padding: 12px 4px; }
li + li { margin-top: 4px; }
.result { display: block; padding: 12px 14px; border-radius: 10px; overflow-wrap: anywhere; scroll-margin: 86px 0 12px; }
.result:hover, .result:focus-visible, .search-body:has(input:focus) li:first-child .result {
  background: var(--flint-tint);
}
.result > * { display: block; line-height: 1.55; }
.result span { color: var(--vp-c-text-2); font-size: 14px; }
mark { background: var(--vp-c-brand-1); color: var(--vp-c-bg); border-radius: 3px; }
</style>
