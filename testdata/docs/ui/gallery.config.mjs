import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'

// Build the same page as the starter with the documented SDK and no host.
export default defineConfig(async ({ mode }) => {
  if (!['react', 'vue'].includes(mode)) throw new Error('Expected React or Vue')
  const { flintBuild } = await import('@assurrussa/flint-' + mode + '/build')
  const config = await flintBuild(mode, { entry: './gallery.ts' })
  // This page always opens the gallery. Fetch its static dependencies together
  // instead of splitting them for reuse by unrelated admin routes.
  const { groups } = config.build.rolldownOptions.output.codeSplitting
  const gallery = groups.find(group => group.name === 'gallery')
  gallery.includeDependenciesRecursively = true
  gallery.priority = 0
  config.plugins.push({
    name: 'gallery-html',
    generateBundle(_, bundle) {
      // The SDK normally resolves the route after startup. Here it is known
      // up front, so preload only its static imports, not lazy editors.
      const files = new Set()
      function preload(chunk) {
        if (files.has(chunk.fileName)) return
        files.add(chunk.fileName)
        for (const file of chunk.imports) preload(bundle[file])
      }
      for (const chunk of Object.values(bundle)) {
        if (chunk.type === 'chunk' && (chunk.isEntry || chunk.name === 'gallery' || chunk.name === 'flint-core')) preload(chunk)
      }
      const links = [...files].map(file => `<link rel="modulepreload" href="./${file}">`).join('\n  ')
      const html = readFileSync(new URL('./gallery.html', import.meta.url), 'utf8').replace('<!-- preload -->', links)
      for (const fileName of ['index.html', 'inline.html']) {
        const source = html.replace('EXAMPLES_ONLY', String(fileName === 'inline.html'))
        this.emitFile({ type: 'asset', fileName, source })
      }
    },
  })
  return config
})
