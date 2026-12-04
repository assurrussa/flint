import { defineConfig } from 'vite'

import { flintBuild } from './tools/build.mjs'

export default defineConfig(({ mode }) => {
  if (mode !== 'react' && mode !== 'vue') throw new Error('Use --mode react or --mode vue')
  return flintBuild(mode, {
    entry: `./src/${mode}/entry.ts`,
    outDir: `dist/${mode}`,
  })
})
