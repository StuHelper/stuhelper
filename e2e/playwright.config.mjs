import { defineConfig } from '@playwright/test'
const preview = (name, port) => ({
  command: `exec node ../node_modules/vite/bin/vite.js preview ../apps/${name} --host 127.0.0.1 --port ${port} --strictPort`,
  // A subpath Admin build must not change the Web app's base.
  env: { VITE_BASE: name === 'admin' ? process.env.VITE_BASE || '/' : '/' },
  url: 'http://127.0.0.1:' + port + (name === 'admin' ? process.env.VITE_BASE || '/' : '/'),
})
// Verify actual router links under the deployment base without changing the
// root build used by the other specs or the Web preview on port 4311.
const admin = preview('admin', 4312)
if (process.env.STUHELPER_E2E_ADMIN_SUBPATH === '1') {
  admin.env = { VITE_BASE: '/admin/' }
  admin.url = new URL('/admin/', admin.url).href
  admin.command =
    'node ../node_modules/vite/bin/vite.js build ../apps/admin --outDir dist/subpath && ' +
    admin.command + ' --outDir dist/subpath'
}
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
    admin,
  ],
})
