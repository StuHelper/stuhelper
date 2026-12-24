import { defineConfig } from 'weapp-vite/config'
import { TDesignResolver } from 'weapp-vite/resolvers'

export default defineConfig({
  define: { global: 'globalThis' },
  weapp: {
    srcRoot: 'src',
    npm: { enable: true, pruneUnusedFiles: true },
    autoImportComponents: { resolvers: [TDesignResolver()], typedComponents: true },
    appPrelude: false,
    chunks: { dynamicImports: 'native' },
  },
})
