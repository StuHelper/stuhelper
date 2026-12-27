import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
const proxy = { '/api': process.env.API_TARGET ?? 'http://127.0.0.1:8080' }
export default defineConfig({
  build: {
    assetsInlineLimit: (file) => file.endsWith('.wasm') ? false : undefined,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (/\/node_modules\/@codemirror\/(view|state)\//.test(id)) return 'cm-view'
          if (/\/node_modules\/(@vue\/|vue\/|vue-router\/)/.test(id)) return 'vue'
          if (/\/node_modules\/(@intlify\/|vue-i18n\/)/.test(id)) return 'i18n'
          if (id.includes('/node_modules/@tanstack/')) return 'query'
        },
      },
    },
  },
  base: process.env.VITE_BASE ?? '/',
  plugins: [vue()],
  server: { proxy },
  preview: { proxy },
})
