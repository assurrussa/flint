import DefaultTheme from 'vitepress/theme-without-fonts'
import Layout from './Layout.vue'
import Context7Questions from './Context7Questions.vue'
import DraftPreview from './DraftPreview.vue'
import FlintHome from './FlintHome.vue'
import '../../../ui/src/shared/fonts/fonts.css'
import './style.css'

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app }) {
    app.component('Context7Questions', Context7Questions)
    app.component('FlintHome', FlintHome)
    app.component('DraftPreview', DraftPreview)
  },
}
