import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  server: {
    proxy: {
      '/transmission': 'http://192.168.8.1:9091',
      '/api': 'http://127.0.0.1:9092'
    }
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true
  }
});
