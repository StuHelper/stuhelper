import { defineConfig } from 'weapp-vite/config'
import { TDesignResolver } from 'weapp-vite/resolvers'
import { MINIPROGRAM_CODE_SPLITTING, MINIPROGRAM_GLOBAL_DEFINE } from '../../scripts/miniprogram-define.mjs'

export default defineConfig({
  define: MINIPROGRAM_GLOBAL_DEFINE,
  build: {
    minify: true,
    cssMinify: false,
    rolldownOptions: { output: { codeSplitting: MINIPROGRAM_CODE_SPLITTING } },
  },
  weapp: {
    srcRoot: 'src',
    npm: { enable: true, pruneUnusedFiles: true },
    autoImportComponents: { resolvers: [TDesignResolver()], typedComponents: true },
    appPrelude: false,
    injectWebRuntimeGlobals: false,
    chunks: { dynamicImports: 'native' },
  },
})
