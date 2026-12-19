<script setup>
import { computed, ref, watch } from 'vue'
import { useData, withBase } from 'vitepress'

const { frontmatter } = useData()
const questions = frontmatter.value.questions
const topic = ref(questions[0].id)
const language = ref('English')
const current = computed(() => questions.find(item => item.id === topic.value))
const question = computed(() => language.value === 'Russian' ? current.value.ru : current.value.en)
const prompt = computed(() => {
  const { query, language: hint } = current.value
  return [
    'Use Context7 /assurrussa/flint for Laravel Go.',
    'Search in English.' + (hint ? ' Prefer ' + hint + ' examples.' : ''),
    query,
    'Answer in ' + language.value + ' and cite the Flint guide.',
  ].join('\n')
})
const feedback = ref('')
watch(prompt, () => { feedback.value = '' })
async function copy() {
  const text = prompt.value
  try {
    await navigator.clipboard.writeText(text)
    if (text === prompt.value) feedback.value = 'Copied'
  } catch {
    if (text === prompt.value) feedback.value = 'Select the text above to copy it manually.'
  }
}
</script>

<template>
  <ClientOnly>
    <section class="questions" aria-label="Context7 questions">
      <div class="choices">
        <label>Topic
          <select v-model="topic">
            <option v-for="item in questions" :key="item.id" :value="item.id">{{ item.title }}</option>
          </select>
        </label>
        <label>Answer in
          <select v-model="language">
            <option>English</option>
            <option>Russian</option>
          </select>
        </label>
      </div>
      <p v-if="question !== current.query" class="question" :lang="language === 'Russian' ? 'ru' : 'en'">
        {{ question }}
      </p>
      <p class="prompt" aria-live="polite">{{ prompt }}</p>
      <div class="actions">
        <button type="button" @click="copy">Copy prompt</button>
        <a :href="withBase(current.url)">Read {{ current.guide }}</a>
      </div>
      <span role="status">{{ feedback }}</span>
    </section>
  </ClientOnly>
</template>

<style scoped>
.questions {
  padding: clamp(14px, 3vw, 22px);
  border-radius: 14px;
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg-alt);
  font-size: 14px;
}
.choices, .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.choices label { display: grid; gap: 5px; min-width: 0; flex: 1 1 8em; font-weight: 600; }
.choices label:first-child { flex: 2 1 15em; }
.choices select {
  appearance: auto;
  cursor: pointer;
  min-width: 0;
  width: 100%;
  padding: 0 8px;
  height: 2.75em;
  font-size: 16px;
  color: var(--vp-c-text-1);
  background: var(--vp-c-bg);
  border: 1px solid var(--vp-c-divider);
  border-radius: 8px;
}
.questions .question { font-weight: 600; }
.questions .prompt {
  white-space: pre-line;
  user-select: all;
  line-height: 1.65;
  font-family: var(--vp-font-family-mono);
}
.actions { column-gap: 18px; row-gap: 4px; }
.actions a { display: inline-flex; align-items: center; min-height: 44px; overflow-wrap: anywhere; }
.actions button {
  min-height: 44px;
  padding: 8px 16px;
  border-radius: 9px;
  background: var(--vp-c-brand-3);
  color: white;
  font-weight: 600;
}
.actions button:hover { background: var(--vp-c-brand-1); color: var(--vp-c-bg); }
[role="status"]:not(:empty) { display: block; margin-top: 10px; color: var(--vp-c-text-2); }
</style>
