<script setup>
import { computed, ref } from 'vue'
import { useData, withBase } from 'vitepress'

const { theme } = useData()
const { installation, channel, shortVersion, goVersion, laravelVersion, prerelease } = theme.value.manual
const command = 'go get github.com/assurrussa/flint@' + installation
const feedback = ref('')
const views = [
  { label: 'Starter', image: 'starter-dashboard-react', alt: 'React dashboard with order counts, quick actions and recent orders', path: '/examples/starter/' },
  { label: 'My posts', image: 'starter-host-posts-vue', alt: 'Vue post list with edit and trash actions rendered from Go', path: '/docs/standalone-forms' },
  { label: 'Minimal panel', image: 'host-dashboard-react', alt: 'Embedded React dashboard with a single About page and a link to the host application', path: '/docs/first-panel' },
]
const view = ref(0)
const preview = computed(() => views[view.value])
const paths = [
  {
    title: 'Use your existing login',
    path: '/docs/host-application',
    description: 'Mount a panel under /office. Admit staff through a host policy and keep your Laravel session.',
    icon: 'M4 5h16v15H4z M4 9h16 M9 9v11',
  },
  {
    title: 'Start a new application',
    path: '/docs/installation#new-project-without-a-site-login',
    description: 'Set up a separate sign-in, run migrations and create the first administrator.',
    icon: 'M12 3v18 M3 12h18',
  },
  {
    title: 'Build a screen in Go',
    path: '/docs/standalone-forms',
    description: 'List and edit posts with DataGrid and Form. Keep validation and writes in your own handlers.',
    icon: 'm8 6-6 6 6 6 M16 6l6 6-6 6 M14 4l-4 16',
  },
]
const topics = [
  ['Routing and menus', '/docs/routing'],
  ['Roles and permissions', '/docs/access'],
  ['Dashboards and search', '/docs/dashboard'],
  ['Model resources', '/docs/resources'],
  ['Interactive React and Vue example', '/docs/components#try-a-draft-list'],
  ['Console commands', '/docs/cli'],
  ['Go packages', '/reference/packages'],
  ['Client SDK', '/docs/sdk'],
  ['Upgrading Flint', '/docs/upgrading'],
]
async function copy() {
  try {
    await navigator.clipboard.writeText(command)
    feedback.value = 'Copied'
  } catch {
    feedback.value = 'Select the command to copy'
  }
}
</script>

<template>
  <div class="flint-home">
    <section class="hero">
      <div class="hero-text">
        <span class="eyebrow">{{ channel === 'main' ? 'Flint documentation' : 'Flint · ' + shortVersion }}</span>
        <h1>An admin panel for <em>Laravel Go</em></h1>
        <p>Build dashboards, forms and tables in Go. Keep your models, handlers and policies. Flint renders each screen in React or Vue.</p>
        <div class="actions">
          <a class="primary" :href="withBase('/docs/installation')">Get started <span aria-hidden="true">→</span></a>
          <a :href="withBase('/docs/')">Browse the guide</a>
        </div>
      </div>
      <div class="preview">
        <div class="switcher" role="group" aria-label="Admin panel screenshots">
          <button v-for="(item, i) of views" :key="item.image" type="button" :aria-pressed="i === view" @click="view = i">{{ item.label }}</button>
        </div>
        <a :href="withBase(preview.path)" class="preview-image">
          <img :src="withBase('/docs/' + preview.image + '.png')" :alt="preview.alt" width="1280" height="820" fetchpriority="high" />
        </a>
      </div>
    </section>

    <div class="install">
      <div>
        <h2>Add Flint to your app</h2>
        <p>Go {{ goVersion }} · Laravel Go {{ laravelVersion }}{{ prerelease ? ' · Pre-release' : '' }}</p>
      </div>
      <div class="install-command">
        <code>{{ command }}</code>
        <button type="button" @click="copy" :aria-label="feedback || 'Copy installation command'">
          <svg v-if="!feedback" aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8">
            <rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 5V4a1 1 0 0 0-1-1H4a1 1 0 0 0-1 1v11a1 1 0 0 0 1 1h1"/>
          </svg>
          <span role="status">{{ feedback }}</span>
        </button>
      </div>
    </div>

    <section class="learning">
      <h2>Where would you like to start?</h2>
      <div class="paths">
        <a v-for="item of paths" :key="item.path" :href="withBase(item.path)">
          <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path :d="item.icon"/></svg>
          <h3>{{ item.title }} <span aria-hidden="true">→</span></h3>
          <p>{{ item.description }}</p>
        </a>
      </div>
    </section>

    <section class="learning">
      <h2>Explore by topic</h2>
      <div class="topics">
        <a v-for="[label, path] of topics" :key="path" :href="withBase(path)">{{ label }} <span aria-hidden="true">↗</span></a>
      </div>
    </section>
    <footer>
      <span>Flint for Laravel Go · MIT</span>
      <div>
        <a :href="withBase('/llms.txt')" target="_blank" rel="noopener">llms.txt</a>
        <a :href="withBase('/llms-full.txt')" target="_blank" rel="noopener">Full Markdown</a>
        <a href="https://github.com/assurrussa/flint">GitHub</a>
      </div>
    </footer>
  </div>
</template>
