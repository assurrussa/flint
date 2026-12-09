import { defineConfig } from 'vite';

export default defineConfig({
  base: '/vendor/starter/',
  build: {
    rolldownOptions: {
      preserveEntrySignatures: 'exports-only',
      input: { host: 'host.js', 'category-live': 'category-live.js', 'upload-live': 'upload-live.js' },
      output: { entryFileNames: '[name].js' },
    },
  },
});
