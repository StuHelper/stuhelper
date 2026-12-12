import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { root } from './architecture.mjs';
import { gitEnvironment } from './git-environment.mjs';
import { contracts, projects, snapshot, toolchains } from './workspace.mjs';

import scenarios from './business-scenarios.json' with { type: 'json' };

const catalogModule = 'github.com/StuHelper/stuhelper-catalog';
const readers = ['backend', 'web', 'admin'];

export function verifyBusinessReceipt(sources, receipt, build, catalog) {
  for (const name of readers) {
    assert.match(sources[name].revision, /^[0-9a-f]{40}$/);
    assert.deepEqual(receipt.sources[name], { revision: sources[name].revision, dirty: false }, name + ' source mismatch');
  }
  assert(Array.isArray(receipt.checks) && receipt.checks.length && receipt.checks.every(check => check.passed === true),
    'Business checks must be present and successful');
  assert.deepEqual(receipt.checks.map(check => check.scenario).sort(), [...scenarios].sort(),
    'Business checks must cover each required scenario exactly once');
  assert.equal(build.Path, 'github.com/StuHelper/stuhelper-backend/cmd/backend');
  const settings = Object.fromEntries(build.Settings.map(({ Key, Value }) => [Key, Value]));
  assert.equal(settings['vcs.revision'], sources.backend.revision, 'Wrong backend binary revision');
  assert.equal(settings['vcs.modified'], 'false', 'Dirty backend binary');
  assert(!build.Deps.some(dep => dep.Replace), 'Replaced module in backend binary');
  const compiled = build.Deps.find(dep => dep.Path === catalogModule);
  assert(compiled && catalog.Path === catalogModule && !catalog.Replace && catalog.Version && catalog.Sum, 'Missing pinned Catalog');
  assert.equal(compiled.Version, catalog.Version, 'Wrong Catalog version');
  assert.equal(compiled.Sum, catalog.Sum, 'Wrong Catalog checksum');
}

function digest(file) {
  return createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

function assetDigests(directory) {
  const files = fs.readdirSync(directory, { recursive: true }).sort();
  return Object.fromEntries(files.filter(name => fs.lstatSync(path.join(directory, name)).isFile())
    .map(name => [name, digest(path.join(directory, name))]));
}

function run() {
  const repos = Object.fromEntries(projects().map(project => [project.name, project.directory]));
  const before = snapshot().projects;
  for (const name of [...readers, 'sdk-ts', 'miniprogram', 'catalog']) {
    assert(before[name] && !before[name].dirty, 'Expected a clean checkout for ' + name);
  }
  toolchains();
  const sdk = contracts();
  const output = path.resolve(process.env.STUHELPER_BUSINESS_EVIDENCE ??
    path.join(root, '..', '.stuhelper_local', 'business-' + Date.now()));
  fs.mkdirSync(output, { recursive: true, mode: 0o700 });
  const env = {
    ...gitEnvironment(),
    GOWORK: 'off',
    GOFLAGS: '',
    STUHELPER_BUSINESS_EVIDENCE: output,
    STUHELPER_BUSINESS_MINIPROGRAM: repos.miniprogram,
    STUHELPER_BUSINESS_WEB: repos.web,
    STUHELPER_BUSINESS_ADMIN: repos.admin,
    STUHELPER_BUSINESS_SDK: repos['sdk-ts'],
  };
  const options = { cwd: repos.backend, env };
  const go = (...args) => JSON.parse(execFileSync('go', args, { ...options, encoding: 'utf8' }));
  const catalog = go('list', '-mod=readonly', '-m', '-json', catalogModule);
  const required = go('mod', 'edit', '-json', 'go.mod').Require.find(dep => dep.Path === catalogModule);
  assert(required && !catalog.Replace && required.Version === catalog.Version, 'Catalog must match go.mod');
  execFileSync('make', ['check-business'], { ...options, stdio: 'inherit' });
  const binary = path.join(repos.backend, 'bin/stuhelper-backend');
  const build = go('version', '-m', '-json', binary);
  const result = path.join(output, 'result.json');
  const receipt = JSON.parse(fs.readFileSync(result, 'utf8'));
  verifyBusinessReceipt(before, receipt, build, catalog);
  assert.deepEqual(snapshot().projects, before, 'Workspace changed during business checks');
  const artifacts = {
    backend: digest(binary),
    result: digest(result),
    web: digest(path.join(repos.web, 'dist/index.html')),
    admin: digest(path.join(repos.admin, 'dist/index.html')),
  };
  const modules = {};
  const manifest = go('mod', 'edit', '-json', 'go.mod');
  for (const { Path, Version } of manifest.Require.filter(dep => dep.Path.startsWith('github.com/StuHelper/'))) {
    const compiled = build.Deps.find(dep => dep.Path === Path);
    const pin = go('list', '-mod=readonly', '-m', '-json', Path);
    assert(compiled && !pin.Replace && compiled.Sum && compiled.Sum === pin.Sum && compiled.Version === Version,
      'Internal dependency mismatch: ' + Path);
    modules[Path] = { version: Version, sum: compiled.Sum };
  }
  const record = {
    modules,
    assets: Object.fromEntries(['web', 'admin'].map(name => [name, assetDigests(path.join(repos[name], 'dist'))])),
    projects: before, sdk, go: build.GoVersion,
    catalog: { version: catalog.Version, sum: catalog.Sum },
    sha256: artifacts, checks: receipt.checks.length,
  };
  fs.writeFileSync(path.join(output, 'verified.json'), JSON.stringify(record, null, 2) + '\n', { mode: 0o600 });
  console.log('PASS: verified business sources and build in ' + output);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) run();
