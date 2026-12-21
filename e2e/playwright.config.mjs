import { defineConfig } from '@playwright/test'
const preview = (name, port) => ({
  command: `exec node ../node_modules/vite/bin/vite.js preview ../apps/${name} --host 127.0.0.1 --port ${port} --strictPort`,
  url: 'http://127.0.0.1:' + port,
})
const ssoOnly = process.env.STUHELPER_LOCAL_AUTH === '0'
export default defineConfig({
  testDir: '.',
  testMatch: ssoOnly ? 'sso.spec.mjs' : '*.spec.mjs',
  testIgnore: ssoOnly ? [] : ['sso.spec.mjs'],
  workers: 1,
  reporter: 'list',
  outputDir: '../test-results',
  use: { screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: [
    {
      command: 'exec ../bin/server serve',
      url: 'http://127.0.0.1:4310/readyz',
      stderr: 'pipe',
      gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    },
    preview('web', 4311),
    preview('admin', 4312),
  ],
})
