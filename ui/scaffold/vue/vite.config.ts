import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'

export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  fieldsDir: './fields',
  widgetsDir: './widgets',
}))
