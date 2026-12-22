import { defineConfig } from 'vite'
import { flintBuild } from '@assurrussa/flint-react/build'

export default defineConfig(() => flintBuild('react', {
  pagesDir: './pages',
  fieldsDir: './fields',
  widgetsDir: './widgets',
}))
