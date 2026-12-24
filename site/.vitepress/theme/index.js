import DefaultTheme from 'vitepress/theme-without-fonts'
import Layout from './Layout.vue'
import Context7Questions from './Context7Questions.vue'
import ClientPreview from './ClientPreview.vue'
import FlintHome from './FlintHome.vue'
import '../../../ui/src/shared/fonts/fonts.css'
import './style.css'

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app, siteData }) {
    app.component('Context7Questions', Context7Questions)
    app.component('FlintHome', FlintHome)
    app.component('ClientPreview', ClientPreview)
    const manual = siteData.value.themeConfig?.manual || {}
    const enSet = new Set(manual.enPaths || [])
    const ruSet = new Set(manual.ruPaths || [])
    siteData.value = {
      ...siteData.value,
      themeConfig: {
        ...siteData.value.themeConfig,
        i18nRouting: (_data, route, targetLocale) => {
          const rel = route.data?.relativePath || ''
          const path = '/' + rel.replace(/(?:index)?\.md$/, '')
          const hash = route.hash || ''
          if (targetLocale === 'ru') {
            if (path === '/' || path === '') return '/ru/' + hash
            if (path.startsWith('/docs/')) {
              const candidate = '/ru' + path
              return ruSet.has(candidate) ? candidate : '/ru/docs/'
            }
            return '/ru/'
          }
          if (path === '/ru/' || path === '/ru') return '/' + hash
          if (path.startsWith('/ru/docs/')) {
            const candidate = path.slice(3)
            return enSet.has(candidate) ? candidate : '/docs/'
          }
          return '/'
        },
      },
    }
  },
}
