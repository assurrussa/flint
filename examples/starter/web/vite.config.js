import { defineConfig } from 'vite';

export default defineConfig({
  base: '/vendor/starter/',
  build: {
    rolldownOptions: {
      input: 'host.js',
      output: { entryFileNames: 'host.js', codeSplitting: false },
    },
  },
});
