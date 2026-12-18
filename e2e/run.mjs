import { execFileSync } from 'node:child_process'
const run = (cmd, ...args) =>
  execFileSync(cmd, args, {
    stdio: 'inherit',
    env: { ...process.env, GOWORK: 'off', VITE_E2E: '1' },
  })
run('go', 'build', '-o', 'bin/server', './backend/cmd/server')
run('pnpm', 'run', 'build')
run('go', 'run', './e2e')
