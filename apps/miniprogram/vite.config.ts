import { defineConfig } from 'weapp-vite/config'
import { TDesignResolver } from 'weapp-vite/resolvers'
import { MINIPROGRAM_GLOBAL_DEFINE } from '../../scripts/miniprogram-define.mjs'

export default defineConfig({
  define: MINIPROGRAM_GLOBAL_DEFINE,
  weapp: {
    srcRoot: 'src',
    npm: { enable: true, pruneUnusedFiles: true },
    autoImportComponents: { resolvers: [TDesignResolver()], typedComponents: true },
    appPrelude: false,
    chunks: { dynamicImports: 'native' },
  },
})
