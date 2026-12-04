import { defineConfig } from 'vite';

export default defineConfig({
  base: '/vendor/starter/',
  build: {
    rolldownOptions: {
      input: { host: 'host.js', 'category-live': 'category-live.js' },
      output: { entryFileNames: '[name].js' },
    },
  },
});
