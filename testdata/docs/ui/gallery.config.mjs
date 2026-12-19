import { defineConfig } from 'vite'

// Build the same page as the starter with the documented SDK and no host.
export default defineConfig(async ({ mode }) => {
  if (!['react', 'vue'].includes(mode)) throw new Error('Expected React or Vue')
  const { flintBuild } = await import('@assurrussa/flint-' + mode + '/build')
  return flintBuild(mode, { entry: './gallery.ts' })
})
