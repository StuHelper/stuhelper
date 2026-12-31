import { defineConfig } from '@playwright/test'
for (const key of ['E2E_WEB', 'E2E_ADMIN', 'E2E_SPEC', 'API_TARGET']) {
  if (!process.env[key]?.trim()) throw new Error(`Missing ${key}. Run make test-e2e or go run ./e2e -spec <file.spec.mjs>.`)
}
const preview = (name, port) => ({
  command: `exec node ../node_modules/vite/bin/vite.js preview ../apps/${name} --host 127.0.0.1 --port ${port} --strictPort --bypass-lock`,
  // A subpath Admin build must not change the Web app's base.
  env: { VITE_BASE: name === 'admin' ? process.env.VITE_BASE || '/' : '/' },
  url: 'http://127.0.0.1:' + port + (name === 'admin' ? process.env.VITE_BASE || '/' : '/'),
})
// Verify actual router links under the deployment base without changing the
// root build used by the other specs or the Web preview.
const admin = preview('admin', new URL(process.env.E2E_ADMIN).port)
if (process.env.STUHELPER_E2E_ADMIN_SUBPATH === '1') {
  admin.env = { VITE_BASE: '/admin/' }
  admin.url = new URL('/admin/', admin.url).href
  admin.command += ' --outDir dist/subpath'
}
const ssoOnly = process.env.STUHELPER_LOCAL_AUTH === '0'
export default defineConfig({
  testDir: '.',
  testMatch: ssoOnly ? 'sso.spec.mjs' : '*.spec.mjs',
  testIgnore: ssoOnly ? [] : ['sso.spec.mjs'],
  forbidOnly: true,
  workers: 1,
  reporter: 'list',
  outputDir: (process.env.E2E_RESULTS_ROOT || '../test-results') + '/' + process.env.E2E_SPEC,
  use: { screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: [
    {
      command: 'exec ../bin/server serve',
      url: process.env.API_TARGET + '/readyz',
      stderr: 'pipe',
      gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    },
    preview('web', new URL(process.env.E2E_WEB).port),
    admin,
  ],
})
