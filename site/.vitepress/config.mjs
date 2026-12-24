import { readFileSync } from 'node:fs'
import { slug } from 'github-slugger'
import { defineConfig } from 'vitepress'

const manual = JSON.parse(readFileSync('.work/manifest.json', 'utf8'))
const {
  base, here, ref, sidebar, ruSidebar, ruRoutes, versions, channel,
  shortVersion, installation, goVersion, laravelVersion, prerelease, intro, ruIntro,
} = manual

const locales = {
  root: {
    label: 'English',
    lang: 'en-US',
    title: 'Flint',
    description: intro,
    themeConfig: {
      nav: [
        { text: 'Guide', link: '/docs/', activeMatch: '^/(docs|examples|integrations|realtime)/' },
        { text: 'API', link: '/reference/packages', activeMatch: '^/reference/' },
        { text: 'Context7', link: 'https://context7.com/assurrussa/flint', target: '_blank' },
      ],
      sidebar,
      outline: { level: [2, 3], label: 'On this page' },
      docFooter: { prev: 'Previous', next: 'Next' },
      langMenuLabel: 'Change language',
    },
  },
}

if (ruRoutes?.length) {
  locales.ru = {
    label: 'Русский',
    lang: 'ru-RU',
    link: '/ru/',
    title: 'Flint',
    description: ruIntro,
    themeConfig: {
      nav: [
        { text: 'Руководство', link: '/ru/docs/', activeMatch: '^/ru/docs/' },
        { text: 'API (EN)', link: '/reference/packages', activeMatch: '^/reference/' },
        { text: 'Context7', link: 'https://context7.com/assurrussa/flint', target: '_blank' },
      ],
      sidebar: ruSidebar,
      outline: { level: [2, 3], label: 'На этой странице' },
      docFooter: { prev: 'Назад', next: 'Далее' },
      langMenuLabel: 'Сменить язык',
      returnToTopLabel: 'Наверх',
      sidebarMenuLabel: 'Меню',
      darkModeSwitchLabel: 'Тема',
    },
  }
}

export default defineConfig({
  title: 'Flint',
  description: intro,
  srcDir: '.work/source',
  srcExclude: ['public/**'],
  base,
  cleanUrls: true,
  router: { prefetchLinks: false },
  locales,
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
    i18nRouting: false,
    socialLinks: [{ icon: 'github', link: 'https://github.com/assurrussa/flint' }],
    manual: {
      ref, versions, channel, shortVersion, installation, goVersion, laravelVersion, prerelease,
      enPaths: manual.enPaths || [], ruPaths: manual.ruPaths || [],
    },
  },
})
