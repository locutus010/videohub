/// <reference types="vitest/config" />
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  // Der Player-Chunk (Video.js-Skin + hls.js, ca. 1 MB, 280 kB gzip) wird erst beim Öffnen
  // eines Videos per import() geladen; die Startseite bleibt klein.
  build: { chunkSizeWarningLimit: 1100 },
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  test: { environment: 'jsdom', include: ['src/**/*.test.ts'] },
});
