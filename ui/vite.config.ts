import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'

import tsconfig from './tsconfig.json' with { type: 'json' }

import { flintBuild } from './tools/build.mjs'

export default defineConfig(async ({ mode }) => {
  if (mode !== 'react' && mode !== 'vue') throw new Error('Use --mode react or --mode vue')
  const config = await flintBuild(mode, {
    entry: `./src/${mode}/entry.ts`,
    outDir: `dist/${mode}`,
  })
  // Run the gallery's public package imports against the same local source.
  const alias = Object.entries(tsconfig.compilerOptions.paths).map(([name, paths]) => ({
    find: new RegExp('^' + name + '$'),
    replacement: fileURLToPath(new URL(paths[0], import.meta.url)),
  }))
  return { ...config, resolve: { ...config.resolve, alias } }
})
