import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'

// Build the same page as the starter with the documented SDK and no host.
export default defineConfig(async ({ mode }) => {
  if (!['react', 'vue'].includes(mode)) throw new Error('Expected React or Vue')
  const { flintBuild } = await import('@assurrussa/flint-' + mode + '/build')
  const config = await flintBuild(mode, { entry: './gallery.ts', gallery: true })
  // The docs have one route. Keep shared dependencies in the first render,
  // then fetch the remaining examples and their sources in one background chunk.
  const split = config.build.rolldownOptions.output.codeSplitting
  split.groups = split.groups.filter(group => !['datagrid', 'flint-document', 'markdown-editor', 'code-editor'].includes(group.name))
  const gallery = split.groups.find(group => group.name === 'gallery')
  gallery.includeDependenciesRecursively = true
  gallery.priority = 2
  split.groups.push({
    name: 'exampleCatalog', test: /\/exampleCatalog\.(?:ts|js)$/, priority: 1, includeDependenciesRecursively: true,
  })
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
