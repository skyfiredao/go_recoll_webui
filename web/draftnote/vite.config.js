import { defineConfig } from 'vite';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  base: '/draftnote/assets/',
  build: {
    outDir: '../../internal/server/assets/draftnote',
    emptyOutDir: false,
    sourcemap: false,
    rollupOptions: {
      input: {
        draftnote: fileURLToPath(new URL('./src/main.js', import.meta.url)),
        wiki: fileURLToPath(new URL('./src/wiki.js', import.meta.url)),
      },
      output: {
        entryFileNames: '[name].js',
        chunkFileNames: 'chunks/[name]-[hash].js',
        assetFileNames: (asset) => asset.names.some((name) => name.endsWith('.css')) ? 'draftnote.css' : '[name]-[hash][extname]',
      },
    },
  },
});
