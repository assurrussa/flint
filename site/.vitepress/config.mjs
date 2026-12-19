import { readFileSync } from 'node:fs'
import { slug } from 'github-slugger'
import { defineConfig } from 'vitepress'

const manual = JSON.parse(readFileSync('.work/manifest.json', 'utf8'))
const { base, here, ref, sidebar, versions, channel, shortVersion, installation, goVersion, laravelVersion, prerelease, intro } = manual

export default defineConfig({
  title: 'Flint',
  description: intro,
  srcDir: '.work/source',
  srcExclude: ['public/**'],
  lang: 'en-US',
  base,
  cleanUrls: true,
  router: { prefetchLinks: false },
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: base + 'mark.svg' }],
    ['link', { rel: 'alternate', type: 'text/plain', title: 'Documentation for AI', href: base + 'llms.txt' }],
    ...(channel === 'main' ? [] : [['meta', { name: 'robots', content: 'noindex' }]]),
    ['meta', { name: 'theme-color', content: '#b01f40' }],
  ],
  sitemap: channel === 'main' ? { hostname: here } : undefined,
  transformHead({ pageData }) {
    if (pageData.isNotFound) return []
    const url = here + pageData.relativePath.replace(/(?:index)?\.md$/, '')
    return [['link', { rel: 'canonical', href: url }]]
  },
  markdown: {
    anchor: { slugify: slug },
    attrs: false, emoji: false, include: false,
    theme: { light: 'github-light', dark: 'github-dark' },
    languageAlias: { dotenv: 'shellscript', csv: 'text' },
    image: { lazyLoading: true },
  },
  themeConfig: {
    logo: '/mark.svg',
    siteTitle: 'Flint',
    nav: [
      { text: 'Guide', link: '/docs/', activeMatch: '^/(docs|examples|integrations|realtime|notifyhub)/' },
      { text: 'API', link: '/reference/packages', activeMatch: '^/reference/' },
      { text: 'Context7', link: 'https://context7.com/assurrussa/flint', target: '_blank' },
    ],
    sidebar,
    socialLinks: [{ icon: 'github', link: 'https://github.com/assurrussa/flint' }],
    manual: { ref, versions, channel, shortVersion, installation, goVersion, laravelVersion, prerelease },
    outline: { level: [2, 3], label: 'On this page' },
    docFooter: { prev: 'Previous', next: 'Next' },
  },
})
