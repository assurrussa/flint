import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-vue/build'
// Optional: uncomment after installing @tailwindcss/vite
// import tailwindcss from '@tailwindcss/vite'

export default defineConfig(() => flintBuild('vue', {
  pagesDir: './pages',
  fieldsDir: './fields',
  cellsDir: './cells',
  widgetsDir: './widgets',
  // plugins: [tailwindcss()],
}))
