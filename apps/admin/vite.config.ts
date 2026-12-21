import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const proxy = { '/api': process.env.API_TARGET ?? 'http://127.0.0.1:8080' }
export default defineConfig({
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (/\/node_modules\/(@vue\/|vue\/|vue-router\/)/.test(id)) return 'vue'
          if (/\/node_modules\/(@intlify\/|vue-i18n\/)/.test(id)) return 'i18n'
          if (id.includes('/node_modules/@tanstack/')) return 'query'
          if (id.includes('/node_modules/@ant-design/')) return 'icons'
          if (/\/ant-design-vue\/es\/(vc-table|table|pagination)\//.test(id)) return 'table'
          if (
            /\/ant-design-vue\/es\/(vc-select|select|vc-tree|tree|tree-select|form|input|input-number|vc-input-number)\//.test(
              id,
            )
          )
            return 'forms'
          if (
            /\/ant-design-vue\/es\/(_util|style|theme|config-provider|locale|vc-trigger|vc-align|vc-motion)\//.test(
              id,
            )
          )
            return 'antd-core'
        },
      },
    },
  },
  base: process.env.VITE_BASE ?? '/',
  plugins: [vue(), tailwindcss()],
  server: { proxy },
  preview: { proxy },
})
