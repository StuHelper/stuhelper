import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { gitEnvironment } from './git-environment.mjs';

test('Git fixtures cannot modify the repository supplied by their caller', t => {
  const caller = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-fixture-caller-'));
  t.after(() => fs.rmSync(caller, { recursive: true, force: true }));
  const env = gitEnvironment();
  delete env.NODE_TEST_CONTEXT;
  const git = (...args) => execFileSync('git', ['-C', caller, '-c', 'core.hooksPath=/dev/null',
    '-c', 'commit.gpgSign=false', ...args], { env, encoding: 'utf8', stdio: 'pipe' }).trim();
  git('init', '-q', '-b', 'caller');
  git('config', 'user.name', 'Original Author');
  git('config', 'user.email', 'original@example.invalid');
  git('commit', '--allow-empty', '-qm', 'caller');
  fs.writeFileSync(path.join(caller, 'original.txt'), 'caller data\n');
  git('add', 'original.txt');
  const repository = path.join(caller, '.git');
  const state = () => ({
    head: git('rev-parse', 'HEAD'),
    branch: git('rev-parse', '--abbrev-ref', 'HEAD'),
    refs: git('show-ref'),
    config: fs.readFileSync(path.join(repository, 'config'), 'utf8'),
    status: git('status', '--porcelain'),
    index: git('ls-files', '--stage'),
  });
  const before = state();
  const fixtureTests = ['integration-browser-refs', 'integration-refs', 'staged-architecture', 'workspace'];
  const files = fixtureTests.map(name => fileURLToPath(new URL(`${name}.test.mjs`, import.meta.url)));
  const result = spawnSync(process.execPath, ['--test', '--test-concurrency=1', ...files], {
    cwd: caller, encoding: 'utf8', timeout: 30_000,
    env: { ...env, GIT_DIR: repository, GIT_WORK_TREE: caller, GIT_INDEX_FILE: path.join(repository, 'index') },
  });
  assert.ifError(result.error);
  assert.deepEqual(state(), before);
  assert.equal(result.status, 0, result.stdout + result.stderr);
});
