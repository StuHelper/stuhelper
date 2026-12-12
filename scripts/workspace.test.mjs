import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { test } from 'node:test';
import { execFileSync } from 'node:child_process';
import YAML from 'yaml';
import { verifyLocalePolicy, goWorkspace, parseCommand, opsDatabase, verifyWorkspaceScenarios, verifyScenarios, verifyClientScenarios, verifyContractSource, verifyClientContracts, verifySdkContracts, verifyClientSdkDependency } from './workspace.mjs';
import { gitEnvironment } from './git-environment.mjs';

const digest = text => crypto.createHash('sha256').update(text).digest('hex');

test('platform snapshots require the committed contract, generated SDK, and behavior cases', () => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-contract-'));
  try {
    fs.mkdirSync(path.join(directory, 'contracts'));
    fs.mkdirSync(path.join(directory, 'src/api'), { recursive: true });
    const files = {
      'contracts/platform.openapi.yaml': 'contracts/platform.openapi.yaml',
      'sdk/platform.gen.ts': 'src/api/platform.gen.ts',
      'contracts/client-cases.json': 'contracts/client-cases.json',
    };
    const blobs = {
      'contracts/platform.openapi.yaml': Buffer.from('openapi: 3.1.0\ninfo:\n  version: 0.1.0\n'),
      'sdk/platform.gen.ts': Buffer.from('export interface PlatformPaths {}\n'),
      'contracts/client-cases.json': Buffer.from('[]\n'),
    };
    const source = {
      repository: 'StuHelper/stuhelper-platform', revision: 'a'.repeat(40), version: '0.1.0', files,
      sha256: Object.fromEntries(Object.entries(files).map(([providerPath, localPath]) => [localPath, digest(blobs[providerPath])])),
    };
    for (const [providerPath, localPath] of Object.entries(files)) fs.writeFileSync(path.join(directory, localPath), blobs[providerPath]);
    const provider = { name: 'platform', url: 'https://github.com/StuHelper/stuhelper-platform.git' };
    const client = { name: 'web', directory };
    const verify = candidate => verifyContractSource(provider, client, 'platform', candidate, (revision, file) => {
      assert.equal(revision, source.revision);
      return blobs[file];
    });
    assert.deepEqual(verify(source), { providerContract: 'contracts/platform.openapi.yaml', clientContract: 'contracts/platform.openapi.yaml' });
    assert.throws(() => verify({ ...source, files: {} }), /file mapping/i);
    assert.throws(() => verify({ ...source, version: undefined }), /version/i);
    assert.throws(() => verify({ ...source, sha256: source.sha256['contracts/platform.openapi.yaml'] }), /digest/i);
    const { 'contracts/client-cases.json': omitted, ...partialDigests } = source.sha256;
    assert(omitted);
    assert.throws(() => verify({ ...source, sha256: partialDigests }), /digest/i);
    for (const providerPath of ['sdk/platform.gen.ts', 'contracts/client-cases.json']) {
      const localPath = files[providerPath];
      fs.writeFileSync(path.join(directory, localPath), 'replaced bytes\n');
      assert.throws(() => verify({ ...source, sha256: { ...source.sha256, [localPath]: digest('replaced bytes\n') } }), /Snapshot differs/);
      fs.writeFileSync(path.join(directory, localPath), blobs[providerPath]);
    }
  } finally { fs.rmSync(directory, { recursive: true }); }
});

test('workspace generation uses installed Go repositories and preserves custom files', () => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-workspace-'));
  try {
    fs.mkdirSync(path.join(directory, 'architecture'));
    fs.mkdirSync(path.join(directory, 'workspace/platform'), { recursive: true });
    fs.writeFileSync(path.join(directory, 'architecture/toolchains.yaml'), '{"go":"1.27.3"}');
    fs.writeFileSync(path.join(directory, 'mani.yaml'), 'projects:\n  platform:\n    path: workspace/platform\n  web:\n    path: workspace/web\n');
    fs.writeFileSync(path.join(directory, 'workspace/platform/go.mod'), 'module example.test/platform\n');
    goWorkspace(directory);
    const output = path.join(directory, 'go.work');
    assert.match(fs.readFileSync(output, 'utf8'), /workspace\/platform/);
    assert.doesNotMatch(fs.readFileSync(output, 'utf8'), /workspace\/web/);
    fs.mkdirSync(path.join(directory, 'custom'));
    fs.writeFileSync(path.join(directory, 'custom/go.mod'), 'module example.test/custom\ngo 1.27.3\n');
    fs.appendFileSync(output, '// custom local module\nuse ./custom\n');
    goWorkspace(directory);
    assert.match(fs.readFileSync(output, 'utf8'), /custom local module/);
    assert.match(fs.readFileSync(output, 'utf8'), /use \.\/custom/);
  } finally { fs.rmSync(directory, { recursive: true }); }
});

test('implemented scenarios reference an existing specification and executable test', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-scenario-'));
  t.after(() => fs.rmSync(directory, { recursive: true }));
  fs.writeFileSync(path.join(directory, 'spec.md'), '| MOD-06 | condition | result |');
  fs.writeFileSync(path.join(directory, 'module_test.go'), 'func TestOptional(t *testing.T) {}');
  const definition = { specifications: ['spec.md'], scenario_tests: { 'MOD-06': ['module_test.go#TestOptional'] } };
  verifyScenarios(directory, definition, directory);
  fs.writeFileSync(path.join(directory, 'spec.md'), '| MOD-06：condition | result |');
  verifyScenarios(directory, definition, directory);
  fs.appendFileSync(path.join(directory, 'spec.md'), '\n| AE-ACCESS-07：denied | closed |\n| SV-TEACHER-01 | verified |\n| I18N-06 | RTL |');
  for (const id of ['AE-ACCESS-07', 'SV-TEACHER-01', 'I18N-06']) verifyScenarios(directory, { ...definition, scenario_tests: { [id]: ['module_test.go#TestOptional'] } }, directory);
  assert.throws(() => verifyScenarios(directory, { ...definition, scenario_tests: { 'AE-ACCESS-99': ['module_test.go#TestOptional'] } }, directory), /Unknown implemented scenario/);
  assert.throws(() => verifyScenarios(directory, { ...definition, scenario_tests: { 'ae-ACCESS-07': ['module_test.go#TestOptional'] } }, directory), /Invalid scenario/);
  assert.throws(() => verifyScenarios(directory, { ...definition, scenario_tests: { 'MOD-99': ['module_test.go#TestOptional'] } }, directory), /Unknown implemented scenario/);
  fs.writeFileSync(path.join(directory, 'plugin.test.mjs'), "test('private messages #1', () => {});");
  verifyScenarios(directory, { ...definition, scenario_tests: { 'MOD-06': ['plugin.test.mjs#private messages #1'] } }, directory);
  assert.throws(() => verifyScenarios(directory, { ...definition, scenario_tests: { 'MOD-06': ['plugin.test.mjs#missing test'] } }, directory), /Missing scenario test/);
  fs.writeFileSync(path.join(directory, 'module_test.go'), '// func TestOptional(t *testing.T) {}');
  assert.throws(() => verifyScenarios(directory, definition, directory), /Missing scenario test/);
  fs.writeFileSync(path.join(directory, 'module_test.go'), '');
  assert.throws(() => verifyScenarios(directory, definition, directory), /Missing scenario test/);
});

test('client manifests resolve TypeScript and browser tests against central specifications', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-client-scenarios-'));
  t.after(() => fs.rmSync(directory, { recursive: true }));
  fs.writeFileSync(path.join(directory, 'spec.md'), '| RES-CLIENT-01 | Retry original request |');
  fs.writeFileSync(path.join(directory, 'api.test.ts'), "it('retries original request', async () => {});");
  fs.writeFileSync(path.join(directory, 'purchase.spec.mjs'), 'memberTest("waits for delivery; then downloads", async () => {});');
  const manifest = { id: 'web', scenario_tests: { 'RES-CLIENT-01': ['api.test.ts#retries original request', 'purchase.spec.mjs#waits for delivery; then downloads'] } };
  const write = () => fs.writeFileSync(path.join(directory, 'module.json'), JSON.stringify(manifest));
  const definition = { id: 'web', specifications: ['spec.md'] };
  const client = { name: 'web', directory };
  write();
  verifyClientScenarios(directory, definition, client);
  definition.optional = ['catalog', 'favorites'];
  manifest.optional = ['catalog'];
  write();
  assert.throws(() => verifyClientScenarios(directory, definition, client), /web: optional modules/);
  manifest.optional = ['favorites', 'catalog'];
  write();
  verifyClientScenarios(directory, definition, client);
  manifest.scenario_tests['RES-CLIENT-02'] = ['api.test.ts#retries original request'];
  write();
  assert.throws(() => verifyClientScenarios(directory, definition, client), /Unknown implemented scenario/);
  delete manifest.scenario_tests['RES-CLIENT-02'];
  manifest.scenario_tests['RES-CLIENT-01'] = ['purchase.spec.mjs#missing case'];
  write();
  assert.throws(() => verifyClientScenarios(directory, definition, client), /Missing scenario test/);
});

test('locale-parameterized scenarios require the exact behavior name and locale suffix', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-locale-scenario-'));
  t.after(() => fs.rmSync(directory, { recursive: true }));
  fs.writeFileSync(path.join(directory, 'spec.md'), '| MC-01 | Week navigation |');
  const definition = { specifications: ['spec.md'], scenario_tests: { 'MC-01': ['schedule.spec.mjs#week navigation'] } };
  const source = value => fs.writeFileSync(path.join(directory, 'schedule.spec.mjs'), value);
  source('test(`week navigation (${locale})`, async () => {});');
  verifyScenarios(directory, definition, directory);
  for (const value of ['test(`other week navigation (${locale})`, () => {});', 'test(`week navigation extra (${locale})`, () => {});', 'test(`week navigation (${anything})`, () => {});', 'test(`week navigation ${locale}`, () => {});']) {
    source(value);
    assert.throws(() => verifyScenarios(directory, definition, directory), /Missing scenario test/);
  }
});



test('standalone architecture validation is independent of stale sibling checkouts', async t => {
  const { validate, toolchains } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-independent-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'architecture'));
  fs.writeFileSync(path.join(directory, 'mani.yaml'), 'sync_remotes: false\nsync_gitignore: false\nremove_orphaned_worktrees: false\nspecs:\n  default:\n    ignore_errors: false\n    ignore_non_existing: false\nprojects:\n  web:\n    path: workspace/web\n    url: https://github.com/StuHelper/stuhelper-web.git\n    branch: develop\n');
  fs.writeFileSync(path.join(directory, 'architecture/modules.yaml'), 'modules: []\noperations: []\napplications:\n  - repository: StuHelper/stuhelper-web\n');
  const versions = { node: '24.22.1', go: '1.27.3', postgresql: 18, pnpm: '10.33.4', lefthook: '2.2.2' };
  fs.writeFileSync(path.join(directory, 'architecture/toolchains.yaml'), JSON.stringify(versions));
  const pkg = { engines: { node: versions.node, pnpm: versions.pnpm }, packageManager: `pnpm@${versions.pnpm}`, devDependencies: { lefthook: versions.lefthook } };
  fs.writeFileSync(path.join(directory, 'package.json'), JSON.stringify(pkg));
  fs.writeFileSync(path.join(directory, '.node-version'), versions.node);
  fs.writeFileSync(path.join(directory, '.go-version'), versions.go);
  const consumer = path.join(directory, 'workspace/web');
  fs.mkdirSync(path.join(consumer, '.git'), { recursive: true });
  fs.writeFileSync(path.join(consumer, '.node-version'), '22.0.0');
  validate(directory);
  assert.throws(() => toolchains(directory), /node-version/);
  assert.equal(fs.readFileSync(path.join(consumer, '.node-version'), 'utf8'), '22.0.0');
});

test('source records accept official checkout URLs but reject a different repository or dirty candidate', async t => {
  const { snapshot } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-source-record-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const checkout = path.join(directory, 'workspace/platform');
  fs.mkdirSync(checkout, { recursive: true });
  fs.writeFileSync(path.join(directory, 'mani.yaml'), 'projects:\n  platform:\n    path: workspace/platform\n    url: https://github.com/StuHelper/stuhelper-platform.git\n');
  const git = (...args) => execFileSync('git', args, { cwd: checkout, env: gitEnvironment(), encoding: 'utf8', stdio: 'pipe' }).trim();
  git('init', '-q'); git('config', 'user.name', 'Fixture'); git('config', 'user.email', 'fixture@example.test');
  fs.writeFileSync(path.join(checkout, 'source.txt'), 'source\n'); git('add', '.'); git('commit', '-qm', 'fixture');
  git('remote', 'add', 'origin', 'https://github.com/StuHelper/stuhelper-platform');
  assert.equal(snapshot(directory, true).projects.platform.revision, git('rev-parse', 'HEAD'));
  const locked = JSON.parse(fs.readFileSync(path.join(directory, 'workspace.lock.json')));
  locked.projects.platform.tag = 'v0.2.0';
  fs.writeFileSync(path.join(directory, 'workspace.lock.json'), JSON.stringify(locked));
  assert.equal(snapshot(directory).projects.platform.tag, 'v0.2.0');
  locked.projects.platform.revision = 'b'.repeat(40);
  fs.writeFileSync(path.join(directory, 'workspace.lock.json'), JSON.stringify(locked));
  assert.equal(snapshot(directory).projects.platform.tag, undefined);
  git('remote', 'set-url', 'origin', 'git@github.com:StuHelper/stuhelper-platform.git');
  snapshot(directory, true);
  git('remote', 'set-url', 'origin', 'https://github.com/other/stuhelper-platform.git');
  assert.throws(() => snapshot(directory), /Unexpected origin/);
  git('remote', 'set-url', 'origin', 'https://github.com/StuHelper/stuhelper-platform');
  fs.writeFileSync(path.join(checkout, 'source.txt'), 'uncommitted\n');
  assert.throws(() => snapshot(directory, true), /Commit candidate changes/);
});

test('contract provenance retrieves the declared historical commit from a fresh checkout without switching it', async t => {
  const { providerSource } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-provider-history-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const origin = path.join(directory, 'origin'); fs.mkdirSync(origin);
  const git = (cwd, ...args) => execFileSync('git', args, { cwd, env: gitEnvironment(), encoding: 'utf8', stdio: 'pipe' }).trim();
  git(origin, 'init', '-b', 'develop', '-q'); git(origin, 'config', 'user.name', 'Fixture'); git(origin, 'config', 'user.email', 'fixture@example.test');
  fs.mkdirSync(path.join(origin, 'contracts'));
  fs.writeFileSync(path.join(origin, 'contracts/api.yaml'), 'version: old\n'); git(origin, 'add', '.'); git(origin, 'commit', '-qm', 'original');
  const declared = git(origin, 'rev-parse', 'HEAD');
  fs.writeFileSync(path.join(origin, 'contracts/api.yaml'), 'version: current\n'); git(origin, 'add', '.'); git(origin, 'commit', '-qm', 'current');
  const current = git(origin, 'rev-parse', 'HEAD'); const checkout = path.join(directory, 'checkout');
  git(directory, 'clone', '--depth', '1', `file://${origin}`, checkout);
  assert.throws(() => git(checkout, 'cat-file', '-e', `${declared}^{commit}`));
  assert.deepEqual(providerSource(checkout, declared, 'contracts/api.yaml'), Buffer.from('version: old\n'));
  assert.equal(git(checkout, 'rev-parse', 'HEAD'), current);
  assert.equal(git(checkout, 'status', '--porcelain'), '');
});

test('academic snapshots reject forged digests, provider revisions and missing mappings', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-academic-contract-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'contracts'));
  fs.mkdirSync(path.join(directory, 'src/api'), { recursive: true });
  const contract = JSON.stringify({ openapi: '3.1.0', info: { version: '0.1.0' } });
  const generated = 'export interface paths {}';
  fs.writeFileSync(path.join(directory, 'contracts/catalog.openapi.json'), contract);
  fs.writeFileSync(path.join(directory, 'src/api/catalog.gen.ts'), generated);
  const source = { repository: 'StuHelper/stuhelper-catalog', revision: 'a'.repeat(40), version: '0.1.0', files: { 'contracts/catalog.openapi.json': 'contracts/catalog.openapi.json', 'sdk/catalog.gen.ts': 'src/api/catalog.gen.ts' }, sha256: { 'contracts/catalog.openapi.json': digest(contract), 'src/api/catalog.gen.ts': digest(generated) } };
  const provider = { name: 'catalog' }, client = { name: 'web', directory };
  const load = (revision, filename) => {
    assert.equal(revision, source.revision);
    return Buffer.from(filename.startsWith('contracts/') ? contract : generated);
  };
  const verify = candidate => verifyContractSource(provider, client, 'catalog', candidate, load);
  verify(source);
  assert.throws(() => verify({ ...source, files: {} }), /file mapping/i);
  assert.throws(() => verify({ ...source, revision: 'branch' }));
  assert.throws(() => verify({ ...source, sha256: {} }), /digest/i);
  assert.throws(() => verify({ ...source, sha256: { ...source.sha256, 'contracts/undeclared.openapi.json': digest(contract) } }), /digest/i);
  assert.throws(() => verifyContractSource(provider, client, 'catalog', source, () => Buffer.from('different source')), /Snapshot differs/);
  const adminGenerated = 'apps/web-antd/src/api/catalog.gen.ts';
  fs.mkdirSync(path.dirname(path.join(directory, adminGenerated)), { recursive: true });
  fs.writeFileSync(path.join(directory, adminGenerated), generated);
  const adminSource = { ...source, files: { ...source.files, 'sdk/catalog.gen.ts': adminGenerated }, sha256: { 'contracts/catalog.openapi.json': digest(contract), [adminGenerated]: digest(generated) } };
  verifyContractSource(provider, { ...client, name: 'admin' }, 'catalog', adminSource, load);
  assert.throws(() => verifyContractSource(provider, { ...client, name: 'admin' }, 'catalog', source, load), /file mapping/i);
});


test('storage, verification, and session snapshots require each delivered SDK and behavior asset', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-special-contracts-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const client = { name: 'admin', directory };
  const sdkRoot = 'apps/web-antd/src/api';
  const variants = [
    ['storage', 'storage', 'json', {
      'sdk/custody-browser.ts': `${sdkRoot}/custody.ts`,
      'sdk/capacity.ts': `${sdkRoot}/capacity.ts`,
    }],
    ['verification', 'verification', 'yaml', { 'contracts/verification-cases.json': 'contracts/verification-cases.json' }],
    ['session', 'backend', 'json', {}],
  ];
  for (const [name, provider, extension, companions] of variants) {
    const contract = `contracts/${name}.openapi.${extension}`;
    const sdk = `sdk/${name}.gen.ts`;
    const files = { [contract]: contract, [sdk]: `${sdkRoot}/${name}.gen.ts`, ...companions };
    const source = { repository: `StuHelper/stuhelper-${provider}`, revision: 'a'.repeat(40), version: '0.1.0', files, sha256: {} };
    const blobs = new Map();
    for (const [providerPath, localPath] of Object.entries(files)) {
      const bytes = Buffer.from(providerPath === contract ? '{"info":{"version":"0.1.0"}}' : `asset at ${providerPath}\n`);
      const file = path.join(directory, localPath);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, bytes);
      blobs.set(providerPath, bytes);
      source.sha256[localPath] = digest(bytes);
    }
    const verify = candidate => verifyContractSource({ name: provider }, client, name, candidate, (_revision, file) => blobs.get(file));
    verify(source);
    const filesWithoutSdk = { ...files };
    delete filesWithoutSdk[sdk];
    assert.throws(() => verify({ ...source, files: filesWithoutSdk }), /file mapping/i);
    assert.throws(() => verify({ ...source, repository: 'StuHelper/stuhelper-other' }), /provider/i);
  }
});

test('scenario verification obeys the explicit integration checkout scope', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-scope-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.writeFileSync(path.join(directory, 'spec.md'), '| MOD-01 | public |\n| MOD-02 | private |\n');
  fs.mkdirSync(path.join(directory, 'public'));
  fs.writeFileSync(path.join(directory, 'public', 'module_test.go'), 'func TestPublic(t *testing.T) {}');
  const definitions = [{ id: 'platform', repository: 'StuHelper/stuhelper-platform', specifications: ['spec.md'], scenario_tests: {'MOD-01':['module_test.go#TestPublic']} }, {id:'identity',repository:'StuHelper/stuhelper-backend',specifications:['spec.md'],scenario_tests:{'MOD-02':['private_test.go#TestPrivate']}}];
  const records = ['platform','backend'].map(name => ({name,url:`https://github.com/StuHelper/stuhelper-${name}.git`,directory:path.join(directory,name==='platform'?'public':'missing-private')}));
  assert.doesNotThrow(() => verifyWorkspaceScenarios(directory, definitions, records, ['platform']));
  assert.throws(() => verifyWorkspaceScenarios(directory, definitions, records), /ENOENT|Missing scenario test/);
  assert.throws(() => verifyWorkspaceScenarios(directory, definitions, records, ['typo']), /Unknown scenario checkout/);
  fs.rmSync(path.join(directory,'public','module_test.go'));
  assert.throws(() => verifyWorkspaceScenarios(directory, definitions, records, ['platform']), /ENOENT|Missing scenario test/);
});


test('CLI accepts an explicit contract scope without relaxing other commands', () => {
  assert.deepEqual(parseCommand(['contracts','--scope=platform,web,admin']), {command:'contracts',scope:['platform','web','admin'],write:false});
  assert.equal(parseCommand(['snapshot','--write']).write,true);
  for (const args of [['contracts','--write'],['contracts','--scope='],['validate','--scope=platform'],['snapshot','--scope=platform'],['contracts','--scope=platform','extra']]) assert.throws(()=>parseCommand(args));
});


test('runtime module declarations reject library kinds and mismatched capability dependencies', async () => {
  const {verifyRuntimeDescriptor}=await import('./workspace.mjs');
  const definition={id:'catalog',api:1,required:['platform'],optional:['identity'],capabilities:['catalog.read'],capability_requires:{'catalog.read':['identity']}};
  const manifest={id:'catalog',kind:'module',api:1,requires:[{id:'platform',api:1}],optional:[{id:'identity',api:1}],capabilities:['catalog.read'],capability_requires:{'catalog.read':[{id:'identity',api:1}]}};
  verifyRuntimeDescriptor(definition,manifest);
  assert.throws(()=>verifyRuntimeDescriptor(definition,{...manifest,kind:'library'}),/runtime module/);
  assert.throws(()=>verifyRuntimeDescriptor(definition,{...manifest,requires:[]}),/Required dependencies/);
  assert.throws(()=>verifyRuntimeDescriptor(definition,{...manifest,capability_requires:{}}),/Capability dependencies/);
});


test('locale policies retain shared rules and each consumer exceptions across independent releases', () => {
  const old = { default: 'zh-CN', default_time_zone: 'Asia/Shanghai', languages: { 'zh-CN': { direction: 'ltr' }, 'ar-EG': { direction: 'rtl' } }, same_text_exceptions: { web: { languages: {} }, admin: { shared: { brand: { value: 'StuHelper', reason: 'brand' } } } } };
  const current = structuredClone(old);
  current.same_text_exceptions.web.languages['fr-FR'] = { 'nav.campus': { value: 'Campus', reason: 'French word' } };
  verifyLocalePolicy(old, current, 'admin');
  verifyLocalePolicy(current, current, 'web');
  assert.throws(() => verifyLocalePolicy(old, current, 'web'), /locale exceptions/);
  for (const field of ['default', 'default_time_zone', 'languages']) {
    const changed = structuredClone(current);
    changed[field] = field === 'languages' ? { 'ar-EG': { direction: 'ltr' } } : 'changed';
    assert.throws(() => verifyLocalePolicy(changed, current, 'web'), /shared locale policy/);
  }
  const changed = structuredClone(old);
  changed.same_text_exceptions.admin.shared.brand.value = 'unexpected';
  assert.throws(() => verifyLocalePolicy(changed, current, 'admin'), /locale exceptions/);
  assert.throws(() => verifyLocalePolicy(old, current, 'unknown'), /Unknown locale policy application/);
});

test('dynamic client contract gate verifies all declared modules, respects scope, and rejects missing sources', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-dynamic-contracts-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const clientDir = path.join(directory, 'web');
  const platformDir = path.join(directory, 'platform');
  const notifDir = path.join(directory, 'notifications');
  const contribDir = path.join(directory, 'storage-contribution');
  fs.mkdirSync(path.join(clientDir, 'contracts'), { recursive: true });
  fs.mkdirSync(path.join(clientDir, 'src/api'), { recursive: true });
  fs.mkdirSync(path.join(platformDir, 'contracts'), { recursive: true });
  fs.mkdirSync(path.join(notifDir, 'contracts'), { recursive: true });
  fs.mkdirSync(path.join(contribDir, 'contracts'), { recursive: true });

  const rev = 'c'.repeat(40);
  const platformYaml = 'openapi: 3.1.0\ninfo:\n  version: 0.2.0\n';
  fs.writeFileSync(path.join(platformDir, 'contracts/platform.openapi.yaml'), platformYaml);
  fs.writeFileSync(path.join(clientDir, 'contracts/platform.openapi.yaml'), platformYaml);
  fs.writeFileSync(path.join(clientDir, 'src/api/platform.gen.ts'), 'export {};\n');
  fs.writeFileSync(path.join(clientDir, 'contracts/client-cases.json'), '{}\n');
  fs.writeFileSync(path.join(clientDir, 'contracts/platform.source.json'), JSON.stringify({
    repository: 'StuHelper/stuhelper-platform',
    revision: rev,
    version: '0.2.0',
    sha256: {
      'contracts/platform.openapi.yaml': digest(platformYaml),
      'src/api/platform.gen.ts': digest('export {};\n'),
      'contracts/client-cases.json': digest('{}\n'),
    },
    files: {
      'contracts/platform.openapi.yaml': 'contracts/platform.openapi.yaml',
      'sdk/platform.gen.ts': 'src/api/platform.gen.ts',
      'contracts/client-cases.json': 'contracts/client-cases.json',
    },
  }));

  const notifJson = JSON.stringify({ openapi: '3.1.0', info: { version: '0.3.1' } });
  const notifSdk = 'export interface NotificationPaths {}\n';
  fs.mkdirSync(path.join(notifDir, 'notifications/contracts'), { recursive: true });
  fs.writeFileSync(path.join(notifDir, 'notifications/contracts/notifications.openapi.json'), notifJson);
  fs.writeFileSync(path.join(clientDir, 'contracts/notifications.openapi.json'), notifJson);
  fs.writeFileSync(path.join(clientDir, 'src/api/notifications.gen.ts'), notifSdk);
  fs.writeFileSync(path.join(clientDir, 'contracts/notifications.source.json'), JSON.stringify({
    repository: 'StuHelper/stuhelper-services',
    revision: rev,
    version: '0.3.1',
    files: {
      'notifications/contracts/notifications.openapi.json': 'contracts/notifications.openapi.json',
      'notifications/sdk/notifications.gen.ts': 'src/api/notifications.gen.ts',
    },
    sha256: {
      'contracts/notifications.openapi.json': digest(notifJson),
      'src/api/notifications.gen.ts': digest(notifSdk),
    },
  }));

  const contribJson = JSON.stringify({ openapi: '3.1.0', info: { version: '0.1.0' } });
  const contribSdk = 'export interface ContribPaths {}\n';
  const contribBrowser = 'export const client = true;\n';
  fs.mkdirSync(path.join(contribDir, 'contribution/contracts'), { recursive: true });
  fs.writeFileSync(path.join(contribDir, 'contribution/contracts/contribution.openapi.json'), contribJson);
  fs.writeFileSync(path.join(clientDir, 'contracts/contribution.openapi.json'), contribJson);
  fs.writeFileSync(path.join(clientDir, 'src/api/contribution.gen.ts'), contribSdk);
  fs.writeFileSync(path.join(clientDir, 'src/api/contribution.ts'), contribBrowser);
  fs.writeFileSync(path.join(clientDir, 'contracts/contribution.source.json'), JSON.stringify({
    repository: 'StuHelper/stuhelper-storage',
    revision: rev,
    version: '0.1.0',
    sha256: {
      'contracts/contribution.openapi.json': digest(contribJson),
      'src/api/contribution.gen.ts': digest(contribSdk),
      'src/api/contribution.ts': digest(contribBrowser),
    },
    files: {
      'contribution/contracts/contribution.openapi.json': 'contracts/contribution.openapi.json',
      'contribution/sdk/contribution.gen.ts': 'src/api/contribution.gen.ts',
      'contribution/sdk/browser.ts': 'src/api/contribution.ts',
    },
  }));

  const providerBlobs = new Map([
    [`${platformDir}:contracts/platform.openapi.yaml`, platformYaml],
    [`${platformDir}:sdk/platform.gen.ts`, 'export {};\n'],
    [`${platformDir}:contracts/client-cases.json`, '{}\n'],
    [`${notifDir}:notifications/contracts/notifications.openapi.json`, notifJson],
    [`${notifDir}:notifications/sdk/notifications.gen.ts`, notifSdk],
    [`${contribDir}:contribution/contracts/contribution.openapi.json`, contribJson],
    [`${contribDir}:contribution/sdk/contribution.gen.ts`, contribSdk],
    [`${contribDir}:contribution/sdk/browser.ts`, contribBrowser],
  ]);

  const records = [
    { name: 'platform', url: 'https://github.com/StuHelper/stuhelper-platform.git', directory: platformDir },
    { name: 'services', url: 'https://github.com/StuHelper/stuhelper-services.git', directory: notifDir },
    { name: 'storage', url: 'https://github.com/StuHelper/stuhelper-storage.git', directory: contribDir },
    { name: 'web', url: 'https://github.com/StuHelper/stuhelper-web.git', directory: clientDir },
  ];
  const architecture = {
    modules: [
      { id: 'platform', repository: 'StuHelper/stuhelper-platform' },
      { id: 'notifications', repository: 'StuHelper/stuhelper-services', module_path: 'notifications' },
      { id: 'storage-contribution', repository: 'StuHelper/stuhelper-storage', module_path: 'contribution' },
    ],
    applications: [{ id: 'web', optional: ['notifications', 'storage-contribution'] }],
  };
  const load = (dir, _rev, file) => {
    const key = `${dir}:${file}`;
    assert(providerBlobs.has(key), `Unexpected provider read: ${key}`);
    return Buffer.from(providerBlobs.get(key));
  };

  verifyClientContracts(records, architecture, { name: 'web', directory: clientDir }, undefined, load, () => {});
  verifyContractSource({ name: 'services' }, { name: 'web', directory: clientDir }, 'notifications', JSON.parse(fs.readFileSync(path.join(clientDir, 'contracts/notifications.source.json'), 'utf8')), (_r, f) => load(notifDir, _r, f));

  // Scoped run does not read unscoped provider directories, while still requiring .source.json files to exist.
  verifyClientContracts(
    records,
    architecture,
    { name: 'web', directory: clientDir },
    ['platform', 'web'],
    (dir, _rev, file) => {
      assert.equal(dir, platformDir, 'Should not read unscoped provider');
      return load(dir, _rev, file);
    },
    () => {},
  );

  const generatedNotifications = path.join(clientDir, 'src/api/notifications.gen.ts');
  fs.appendFileSync(generatedNotifications, '// changed after the snapshot\n');
  assert.throws(
    () => verifyClientContracts(records, architecture, { name: 'web', directory: clientDir }, ['platform', 'web'], load, () => {}),
    /Snapshot digest differs: web\/src\/api\/notifications.gen.ts/,
  );
  fs.writeFileSync(generatedNotifications, notifSdk);

  // Declaring another logical module in the same consolidated repository still requires its own .source.json.
  const sharedRepoArchitecture = {
    modules: [
      ...architecture.modules,
      { id: 'search', repository: 'StuHelper/stuhelper-services', module_path: 'search' },
    ],
    applications: [{ id: 'web', optional: ['notifications', 'search', 'storage-contribution'] }],
  };
  assert.throws(
    () => verifyClientContracts(records, sharedRepoArchitecture, { name: 'web', directory: clientDir }, ['platform', 'web'], load, () => {}),
    /Missing client contract source in web: search \(StuHelper\/stuhelper-services\)/,
  );

  // Removing a declared module's .source.json fails immediately instead of silently skipping.
  fs.rmSync(path.join(clientDir, 'contracts/notifications.source.json'));
  assert.throws(
    () => verifyClientContracts(records, architecture, { name: 'web', directory: clientDir }, ['platform', 'web'], load, () => {}),
    /Missing client contract source/,
  );
});

test('toolchains synchronize PostgreSQL, Playwright, tooling tags, catalog entries, and Go directives', async t => {
  const { toolchains, validate } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-toolchains-sync-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'architecture'));
  fs.mkdirSync(path.join(directory, '.github/workflows'), { recursive: true });
  const versions = { node: '24.22.1', go: '1.27.3', postgresql: 18, pnpm: '10.33.4', actionlint: '1.7.12', lefthook: '2.2.2', playwright: '1.64.1', tooling: 'v0.1.9' };
  fs.writeFileSync(path.join(directory, 'architecture/toolchains.yaml'), YAML.stringify(versions));
  fs.writeFileSync(path.join(directory, 'mani.yaml'), YAML.stringify({
    sync_remotes: false,
    sync_gitignore: false,
    remove_orphaned_worktrees: false,
    specs: { default: { ignore_errors: false, ignore_non_existing: false } },
    projects: {
      admin: { path: 'workspace/admin', url: 'https://github.com/StuHelper/stuhelper-admin.git', branch: 'develop', tags: ['frontend', 'code', 'public'] },
      ops: { path: 'workspace/ops', url: 'https://github.com/StuHelper/stuhelper-ops.git', branch: 'develop', tags: ['documents', 'private'] },
      tooling: { path: 'workspace/tooling', url: 'https://github.com/StuHelper/stuhelper-tooling.git', branch: 'develop', tags: ['tooling', 'code', 'public'] },
    },
  }));
  fs.writeFileSync(path.join(directory, 'architecture/modules.yaml'), YAML.stringify({
    schema_version: 2,
    modules: [],
    applications: [{ id: 'admin', repository: 'StuHelper/stuhelper-admin', visibility: 'public' }],
    operations: [{ id: 'ops', repository: 'StuHelper/stuhelper-ops', visibility: 'private' }],
  }));
  fs.writeFileSync(path.join(directory, 'package.json'), JSON.stringify({
    engines: { node: '22.0.0', pnpm: '9.0.0' },
    packageManager: 'pnpm@9.0.0',
    devDependencies: { '@playwright/test': '1.60.0', '@stuhelper/engineering-tools': 'git+https://github.com/StuHelper/stuhelper-tooling.git#v0.1.4', lefthook: '2.0.0' },
  }));
  fs.writeFileSync(path.join(directory, '.github/workflows/checks.yml'), 'uses: StuHelper/stuhelper-tooling/.github/workflows/node-checks.yml@v0.1.4\n');

  const adminDir = path.join(directory, 'workspace/admin');
  fs.mkdirSync(path.join(adminDir, '.git'), { recursive: true });
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify({
    engines: { node: '24.22.1', pnpm: '10.33.4' },
    packageManager: 'pnpm@10.33.4',
    devDependencies: { playwright: 'catalog:', '@stuhelper/engineering-tools': 'git+https://github.com/StuHelper/stuhelper-tooling.git#v0.1.0', lefthook: '2.2.2' },
  }));
  fs.writeFileSync(path.join(adminDir, 'pnpm-workspace.yaml'), 'catalog:\n  playwright: 1.60.0\n');
  fs.writeFileSync(path.join(adminDir, 'go.mod'), 'module example.test/admin\n// go 1.27.3\ngo 1.26.0\n');
  const toolingDir = path.join(directory, 'workspace/tooling');
  fs.mkdirSync(path.join(toolingDir, '.git'), { recursive: true });
  fs.mkdirSync(path.join(toolingDir, 'actions/setup'), { recursive: true });
  fs.writeFileSync(path.join(toolingDir, 'package.json'), '{"devDependencies":{}}');
  const postgresScript = path.join(toolingDir, 'actions/setup/postgres.sh');
  fs.writeFileSync(postgresScript, '#!/usr/bin/env bash\npg_major=19\n');

  toolchains(directory, true, true);
  validate(directory);
  assert.match(fs.readFileSync(path.join(directory, '.github/workflows/checks.yml'), 'utf8'), /@v0\.1\.9/);
  assert.match(fs.readFileSync(path.join(adminDir, 'pnpm-workspace.yaml'), 'utf8'), /playwright: 1\.64\.1/);
  assert.match(fs.readFileSync(path.join(adminDir, 'go.mod'), 'utf8'), /^go 1\.27\.3$/m);
  assert.equal(fs.readFileSync(postgresScript, 'utf8'), '#!/usr/bin/env bash\npg_major=18\n');
  fs.writeFileSync(postgresScript, '#!/usr/bin/env bash\npg_major=19\n');
  assert.throws(() => toolchains(directory), /PostgreSQL major/);
  toolchains(directory, true, true);

  fs.writeFileSync(path.join(adminDir, 'go.mod'), 'module example.test/admin\n// go 1.27.3\ngo 1.26.0\n');
  assert.throws(() => toolchains(directory, false, true), /go\.mod/);
  fs.writeFileSync(path.join(adminDir, 'go.mod'), 'module example.test/admin\ngo 1.27.3\n');

  // Non-root repos may pin @stuhelper/engineering-tools to an exact 40-char commit SHA matching pnpm-lock.yaml
  // and a local commit object in stuhelper-tooling, while floating refs, missing lockfiles, annotated tags,
  // tampered tarballs/resolution types, and unknown SHAs fail without mutating the git checkout.
  fs.rmSync(path.join(toolingDir, '.git'), { recursive: true, force: true });
  const gitEnv = { ...gitEnvironment(), GIT_AUTHOR_NAME: 'Test', GIT_AUTHOR_EMAIL: 'test@example.invalid', GIT_COMMITTER_NAME: 'Test', GIT_COMMITTER_EMAIL: 'test@example.invalid' };
  execFileSync('git', ['-C', toolingDir, 'init', '-q'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'add', '.'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'commit', '-q', '-m', 'init'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'tag', '-a', 'v0.1.9', '-m', 'release'], { env: gitEnv });
  const sha = execFileSync('git', ['-C', toolingDir, 'rev-parse', 'HEAD'], { env: gitEnv, encoding: 'utf8' }).trim();
  const tagObjectSha = execFileSync('git', ['-C', toolingDir, 'rev-parse', 'refs/tags/v0.1.9'], { env: gitEnv, encoding: 'utf8' }).trim();
  const shaSpec = `git+https://github.com/StuHelper/stuhelper-tooling.git#${sha}`;
  const tarball = `https://codeload.github.com/StuHelper/stuhelper-tooling/tar.gz/${sha}`;
  const adminPkg = JSON.parse(fs.readFileSync(path.join(adminDir, 'package.json'), 'utf8'));
  adminPkg.devDependencies['@stuhelper/engineering-tools'] = shaSpec;
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify(adminPkg));

  // Missing pnpm-lock.yaml must fail for SHA pins.
  assert.throws(() => toolchains(directory, false, true), /missing pnpm-lock\.yaml/);

  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: shaSpec, version: tarball } } } },
    packages: { [`@stuhelper/engineering-tools@${tarball}`]: { resolution: { tarball } } },
  }));
  // Mixed revisions across root (tag) and subrepo (SHA) must fail GATE-TOOLCHAIN-UNIFIED.
  assert.throws(() => toolchains(directory, false, true), /GATE-TOOLCHAIN-UNIFIED/);

  // Pinning root to the identical SHA + lockfile passes once all consuming repos agree and match workspace/tooling HEAD.
  const rootPkg = JSON.parse(fs.readFileSync(path.join(directory, 'package.json'), 'utf8'));
  rootPkg.devDependencies['@stuhelper/engineering-tools'] = shaSpec;
  fs.writeFileSync(path.join(directory, 'package.json'), JSON.stringify(rootPkg));
  fs.writeFileSync(path.join(directory, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: shaSpec, version: tarball } } } },
    packages: { [`@stuhelper/engineering-tools@${tarball}`]: { resolution: { tarball } } },
  }));
  toolchains(directory, false, true);

  // Advancing local workspace/tooling HEAD makes older SHA pins fail GATE-TOOLCHAIN-UNIFIED.
  fs.writeFileSync(path.join(toolingDir, 'head-advance.txt'), 'newer\n');
  execFileSync('git', ['-C', toolingDir, 'add', 'head-advance.txt'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'commit', '-q', '-m', 'advance head'], { env: gitEnv });
  assert.throws(() => toolchains(directory, false, true), /does not match local workspace\/tooling HEAD/);
  execFileSync('git', ['-C', toolingDir, 'reset', '--hard', '-q', sha], { env: gitEnv });
  toolchains(directory, false, true);

  // Missing commit present only on a local promisor remote must fail without lazy-fetching
  // (no FETCH_HEAD and no new .git/objects files).
  const promisorOrigin = path.join(directory, 'tooling-promisor-origin.git');
  execFileSync('git', ['clone', '--bare', '-q', toolingDir, promisorOrigin], { env: gitEnv });
  const pushWork = path.join(directory, 'tooling-push-work');
  execFileSync('git', ['clone', '-q', promisorOrigin, pushWork], { env: gitEnv });
  fs.writeFileSync(path.join(pushWork, 'extra.txt'), 'remote-only\n');
  execFileSync('git', ['-C', pushWork, 'add', 'extra.txt'], { env: gitEnv });
  execFileSync('git', ['-C', pushWork, 'commit', '-q', '-m', 'remote only'], { env: gitEnv });
  const remoteOnlySha = execFileSync('git', ['-C', pushWork, 'rev-parse', 'HEAD'], { env: gitEnv, encoding: 'utf8' }).trim();
  execFileSync('git', ['-C', pushWork, 'push', '-q', 'origin', 'HEAD'], { env: gitEnv });
  execFileSync('git', ['-C', promisorOrigin, 'config', 'uploadpack.allowFilter', 'true'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'config', 'core.repositoryformatversion', '1'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'remote', 'add', 'origin', `file://${promisorOrigin}`], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'config', 'extensions.partialClone', 'origin'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'config', 'remote.origin.promisor', 'true'], { env: gitEnv });
  execFileSync('git', ['-C', toolingDir, 'config', 'remote.origin.partialclonefilter', 'blob:none'], { env: gitEnv });

  const listObjectFiles = (dir) => fs.readdirSync(dir, { recursive: true }).sort();
  const objectsBefore = listObjectFiles(path.join(toolingDir, '.git/objects'));
  const remoteOnlySpec = `git+https://github.com/StuHelper/stuhelper-tooling.git#${remoteOnlySha}`;
  const remoteOnlyTarball = `https://codeload.github.com/StuHelper/stuhelper-tooling/tar.gz/${remoteOnlySha}`;
  adminPkg.devDependencies['@stuhelper/engineering-tools'] = remoteOnlySpec;
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify(adminPkg));
  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: remoteOnlySpec, version: remoteOnlyTarball } } } },
    packages: { [`@stuhelper/engineering-tools@${remoteOnlyTarball}`]: { resolution: { tarball: remoteOnlyTarball } } },
  }));
  assert.throws(() => toolchains(directory, false, true), /missing local commit/);
  assert.equal(fs.existsSync(path.join(toolingDir, '.git/FETCH_HEAD')), false);
  assert.deepEqual(listObjectFiles(path.join(toolingDir, '.git/objects')), objectsBefore);

  // Annotated tag object SHA must be rejected even if a refs/replace entry maps it to a commit.
  execFileSync('git', ['-C', toolingDir, 'update-ref', `refs/replace/${tagObjectSha}`, sha], { env: gitEnv });
  const tagSpec = `git+https://github.com/StuHelper/stuhelper-tooling.git#${tagObjectSha}`;
  const tagTarball = `https://codeload.github.com/StuHelper/stuhelper-tooling/tar.gz/${tagObjectSha}`;
  adminPkg.devDependencies['@stuhelper/engineering-tools'] = tagSpec;
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify(adminPkg));
  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: tagSpec, version: tagTarball } } } },
    packages: { [`@stuhelper/engineering-tools@${tagTarball}`]: { resolution: { tarball: tagTarball } } },
  }));
  assert.throws(() => toolchains(directory, false, true), /expected commit object/);

  // Importer version suffix smuggling must fail.
  adminPkg.devDependencies['@stuhelper/engineering-tools'] = shaSpec;
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify(adminPkg));
  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: shaSpec, version: `${tarball}(smuggled` } } } },
    packages: { [`@stuhelper/engineering-tools@${tarball}`]: { resolution: { tarball } } },
  }));
  assert.throws(() => toolchains(directory, false, true), /must exactly equal/);

  // Package resolution type override (directory hijack while keeping tarball) must fail.
  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: shaSpec, version: tarball } } } },
    packages: { [`@stuhelper/engineering-tools@${tarball}`]: { resolution: { type: 'directory', directory: './local', tarball } } },
  }));
  assert.throws(() => toolchains(directory, false, true), /disallowed keys/);

  // Package resolution tarball mismatch with valid importer entry must fail.
  fs.writeFileSync(path.join(adminDir, 'pnpm-lock.yaml'), YAML.stringify({
    importers: { '.': { devDependencies: { '@stuhelper/engineering-tools': { specifier: shaSpec, version: tarball } } } },
    packages: { [`@stuhelper/engineering-tools@${tarball}`]: { resolution: { tarball: 'https://codeload.github.com/StuHelper/stuhelper-tooling/tar.gz/' + 'b'.repeat(40) } } },
  }));
  assert.throws(() => toolchains(directory, false, true), /tarball mismatch/);
  fs.rmSync(path.join(adminDir, 'pnpm-lock.yaml'));

  // Floating branch ref must fail.
  adminPkg.devDependencies['@stuhelper/engineering-tools'] = 'git+https://github.com/StuHelper/stuhelper-tooling.git#develop';
  fs.writeFileSync(path.join(adminDir, 'package.json'), JSON.stringify(adminPkg));
  assert.throws(() => toolchains(directory, false, true), /invalid @stuhelper\/engineering-tools/);
});

test('central sdk-ts contract gate verifies all provider snapshots in src/generated and enforces pinned @stuhelper/sdk on migrated clients', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-sdk-contracts-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const sdkDir = path.join(directory, 'sdk-ts');
  const platformDir = path.join(directory, 'platform');
  const backendDir = path.join(directory, 'backend');
  const catalogDir = path.join(directory, 'catalog');
  const webDir = path.join(directory, 'web');
  for (const dir of [
    path.join(sdkDir, 'contracts'),
    path.join(sdkDir, 'src/generated'),
    path.join(platformDir, 'contracts'),
    path.join(backendDir, 'contracts'),
    path.join(catalogDir, 'contracts'),
    webDir,
  ]) {
    fs.mkdirSync(dir, { recursive: true });
  }

  const rev = 'd'.repeat(40);
  const providerBlobs = new Map();
  const writeSnapshot = (repoName, repoDir, sourceName, fileMap, contractText) => {
    const sha256 = {};
    for (const [providerFile, localFile] of Object.entries(fileMap)) {
      const content = providerFile.includes('.openapi.') ? contractText : `// ${providerFile}\nexport interface paths {}\n`;
      providerBlobs.set(`${repoDir}:${providerFile}`, content);
      const localPath = path.join(sdkDir, localFile);
      fs.mkdirSync(path.dirname(localPath), { recursive: true });
      fs.writeFileSync(localPath, content);
      if (providerFile.includes('.openapi.')) {
        const provPath = path.join(repoDir, providerFile);
        fs.mkdirSync(path.dirname(provPath), { recursive: true });
        fs.writeFileSync(provPath, content);
      }
      sha256[localFile] = digest(content);
    }
    fs.writeFileSync(path.join(sdkDir, `contracts/${sourceName}.source.json`), JSON.stringify({
      repository: `StuHelper/stuhelper-${repoName}`,
      revision: rev,
      version: '1.0.0',
      files: fileMap,
      sha256,
    }));
  };

  writeSnapshot('platform', platformDir, 'platform', {
    'contracts/platform.openapi.yaml': 'contracts/platform.openapi.yaml',
    'sdk/platform.gen.ts': 'src/generated/platform.gen.ts',
    'contracts/client-cases.json': 'contracts/client-cases.json',
  }, 'openapi: 3.1.0\ninfo:\n  version: 1.0.0\n');
  writeSnapshot('platform', platformDir, 'platform-admin', {
    'contracts/admin.openapi.json': 'contracts/platform-admin.openapi.json',
    'sdk/admin.gen.ts': 'src/generated/platform-admin.gen.ts',
  }, JSON.stringify({ openapi: '3.1.0', info: { version: '1.0.0' } }));
  writeSnapshot('platform', platformDir, 'platform-eligibility', {
    'contracts/eligibility.openapi.json': 'contracts/platform-eligibility.openapi.json',
    'sdk/eligibility.gen.ts': 'src/generated/platform-eligibility.gen.ts',
  }, JSON.stringify({ openapi: '3.1.0', info: { version: '1.0.0' } }));
  writeSnapshot('platform', platformDir, 'platform-policy', {
    'contracts/policy.openapi.json': 'contracts/platform-policy.openapi.json',
    'sdk/policy.gen.ts': 'src/generated/platform-policy.gen.ts',
  }, JSON.stringify({ openapi: '3.1.0', info: { version: '1.0.0' } }));
  writeSnapshot('backend', backendDir, 'legal', {
    'contracts/legal.openapi.json': 'contracts/legal.openapi.json',
    'sdk/legal/legal.gen.ts': 'src/generated/legal.gen.ts',
  }, JSON.stringify({ openapi: '3.1.0', info: { version: '1.0.0' } }));
  writeSnapshot('catalog', catalogDir, 'catalog', {
    'contracts/catalog.openapi.json': 'contracts/catalog.openapi.json',
    'sdk/catalog.gen.ts': 'src/generated/catalog.gen.ts',
  }, JSON.stringify({ openapi: '3.1.0', info: { version: '1.0.0' } }));

  const records = [
    { name: 'platform', url: 'https://github.com/StuHelper/stuhelper-platform.git', directory: platformDir },
    { name: 'backend', url: 'https://github.com/StuHelper/stuhelper-backend.git', directory: backendDir },
    { name: 'catalog', url: 'https://github.com/StuHelper/stuhelper-catalog.git', directory: catalogDir },
    { name: 'sdk-ts', url: 'https://github.com/StuHelper/stuhelper-sdk-ts.git', directory: sdkDir },
  ];
  const architecture = {
    modules: [
      { id: 'platform', repository: 'StuHelper/stuhelper-platform' },
      { id: 'catalog', repository: 'StuHelper/stuhelper-catalog' },
    ],
    applications: [{ id: 'web', optional: ['catalog'] }],
  };
  const load = (dir, _rev, file) => Buffer.from(providerBlobs.get(`${dir}:${file}`));

  verifySdkContracts(records, architecture, { name: 'sdk-ts', directory: sdkDir }, undefined, load, () => {});
  fs.rmSync(path.join(sdkDir, 'contracts/platform-policy.source.json'));
  assert.throws(
    () => verifySdkContracts(records, architecture, { name: 'sdk-ts', directory: sdkDir }, undefined, load, () => {}),
    /Missing central SDK contract source in sdk-ts: platform-policy/,
  );

  const sdkSha = 'e'.repeat(40);
  const sdkSpec = `git+https://github.com/StuHelper/stuhelper-sdk-ts.git#${sdkSha}`;
  fs.writeFileSync(path.join(webDir, 'package.json'), JSON.stringify({
    dependencies: { '@stuhelper/sdk': sdkSpec },
  }));
  // Missing pnpm-lock.yaml must fail.
  assert.throws(() => verifyClientSdkDependency({ name: 'web', directory: webDir }), /pnpm-lock\.yaml/);

  const expectedTarball = `https://codeload.github.com/StuHelper/stuhelper-sdk-ts/tar.gz/${sdkSha}`;
  fs.writeFileSync(path.join(webDir, 'pnpm-lock.yaml'), YAML.stringify({
    lockfileVersion: '9.0',
    importers: {
      '.': {
        dependencies: {
          '@stuhelper/sdk': {
            specifier: sdkSpec,
            version: expectedTarball,
          },
        },
      },
    },
    packages: {
      [`@stuhelper/sdk@${expectedTarball}`]: {
        resolution: { gitHosted: true, tarball: expectedTarball },
      },
    },
  }));
  fs.mkdirSync(path.join(sdkDir, '.git'), { recursive: true });
  const checkedCommits = [];
  verifyClientSdkDependency({ name: 'web', directory: webDir }, { name: 'sdk-ts', directory: sdkDir }, (_dir, sha) => {
    checkedCommits.push(sha);
  });
  assert.deepEqual(checkedCommits, [sdkSha]);

  // Forged SHA not found in sdk-ts repository must fail.
  assert.throws(
    () => verifyClientSdkDependency({ name: 'web', directory: webDir }, { name: 'sdk-ts', directory: sdkDir }, () => {
      throw new Error('Not a valid object name');
    }),
    /Not a valid object name/,
  );

  // Spoofed tarball pointing to another SHA with declared SHA smuggled into version suffix must fail.
  const otherTarball = `https://codeload.github.com/StuHelper/stuhelper-sdk-ts/tar.gz/${'f'.repeat(40)}`;
  fs.writeFileSync(path.join(webDir, 'pnpm-lock.yaml'), YAML.stringify({
    lockfileVersion: '9.0',
    importers: {
      '.': {
        dependencies: {
          '@stuhelper/sdk': {
            specifier: sdkSpec,
            version: `${otherTarball}(peer@${sdkSha})`,
          },
        },
      },
    },
    packages: {
      [`@stuhelper/sdk@${otherTarball}`]: {
        resolution: { gitHosted: true, tarball: otherTarball },
      },
    },
  }));
  assert.throws(() => verifyClientSdkDependency({ name: 'web', directory: webDir }), /does not exactly resolve/);

  fs.writeFileSync(path.join(webDir, 'package.json'), JSON.stringify({
    dependencies: { '@stuhelper/sdk': '1.2.3' },
  }));
  fs.writeFileSync(path.join(webDir, 'pnpm-lock.yaml'), YAML.stringify({
    lockfileVersion: '9.0',
    importers: { '.': { dependencies: { '@stuhelper/sdk': { specifier: '1.2.3', version: '1.2.3' } } } },
    packages: { '@stuhelper/sdk@1.2.3': { resolution: { integrity: 'sha512-abc', tarball: 'https://evil.invalid/pkg.tgz' } } },
  }));
  assert.throws(() => verifyClientSdkDependency({ name: 'web', directory: webDir }), /registry integrity resolution only/);
  fs.writeFileSync(path.join(webDir, 'pnpm-lock.yaml'), YAML.stringify({
    lockfileVersion: '9.0',
    importers: { '.': { dependencies: { '@stuhelper/sdk': { specifier: '1.2.3', version: '1.2.3' } } } },
    packages: { '@stuhelper/sdk@1.2.3': { resolution: { integrity: 'sha512-abc', type: 'directory', directory: '../local' } } },
  }));
  assert.throws(() => verifyClientSdkDependency({ name: 'web', directory: webDir }), /registry integrity resolution only/);
  fs.writeFileSync(path.join(webDir, 'pnpm-lock.yaml'), YAML.stringify({
    lockfileVersion: '9.0',
    importers: { '.': { dependencies: { '@stuhelper/sdk': { specifier: '1.2.3', version: '1.2.3' } } } },
    packages: { '@stuhelper/sdk@1.2.3': { resolution: { integrity: 'sha512-abc' } } },
  }));
  verifyClientSdkDependency({ name: 'web', directory: webDir });

  fs.writeFileSync(path.join(webDir, 'package.json'), JSON.stringify({
    dependencies: { '@stuhelper/sdk': 'git+https://github.com/StuHelper/stuhelper-sdk-ts.git#develop' },
  }));
  assert.throws(() => verifyClientSdkDependency({ name: 'web', directory: webDir }), /pinned @stuhelper\/sdk/);
});

test('contracts fails closed when sdk-ts is in scope but checkout or contracts directory is missing', async t => {
  const { contracts } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-missing-sdk-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'architecture'));
  fs.writeFileSync(path.join(directory, 'mani.yaml'), YAML.stringify({
    projects: {
      'sdk-ts': { path: 'workspace/sdk-ts', url: 'https://github.com/StuHelper/stuhelper-sdk-ts.git', branch: 'develop', tags: ['sdk', 'code', 'public'] },
    },
  }));
  fs.writeFileSync(path.join(directory, 'architecture/modules.yaml'), YAML.stringify({
    schema_version: 2,
    modules: [{ id: 'sdk-ts', repository: 'StuHelper/stuhelper-sdk-ts', implementation: 'library' }],
    applications: [],
    operations: [],
  }));
  assert.throws(() => contracts(directory, ['sdk-ts']), /Missing central SDK checkout or contracts directory/);
});

test('contracts forbids local contracts/ directories on web, admin, and miniprogram and enforces uniform @stuhelper/sdk pin', async t => {
  const { contracts } = await import('./workspace.mjs');
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-client-gate-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'architecture'));
  fs.mkdirSync(path.join(directory, 'docs/spec'), { recursive: true });
  fs.writeFileSync(path.join(directory, 'docs/spec/native-clients.md'), '| CLIENT-01 | cond | res |\n');

  const shaA = 'a'.repeat(40);
  const shaB = 'b'.repeat(40);
  const makeClient = (name, sha) => {
    const dir = path.join(directory, 'workspace', name);
    fs.mkdirSync(path.join(dir, 'tests'), { recursive: true });
    const spec = `git+https://github.com/StuHelper/stuhelper-sdk-ts.git#${sha}`;
    const tarball = `https://codeload.github.com/StuHelper/stuhelper-sdk-ts/tar.gz/${sha}`;
    fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({ dependencies: { '@stuhelper/sdk': spec } }));
    fs.writeFileSync(path.join(dir, 'pnpm-lock.yaml'), YAML.stringify({
      lockfileVersion: '9.0',
      importers: { '.': { dependencies: { '@stuhelper/sdk': { specifier: spec, version: tarball } } } },
      packages: { [`@stuhelper/sdk@${tarball}`]: { resolution: { gitHosted: true, tarball } } },
    }));
    fs.writeFileSync(path.join(dir, 'module.json'), JSON.stringify({ id: name, scenario_tests: { 'CLIENT-01': ['tests/ok.test.ts#ok'] } }));
    fs.writeFileSync(path.join(dir, 'tests/ok.test.ts'), "it('ok', () => {})\n");
    return dir;
  };

  const webDir = makeClient('web', shaA);
  const adminDir = makeClient('admin', shaA);
  const mpDir = makeClient('miniprogram', shaA);
  fs.writeFileSync(path.join(directory, 'mani.yaml'), YAML.stringify({
    projects: {
      web: { path: 'workspace/web', url: 'https://github.com/StuHelper/stuhelper-web.git', branch: 'develop', tags: ['frontend', 'code', 'public'] },
      admin: { path: 'workspace/admin', url: 'https://github.com/StuHelper/stuhelper-admin.git', branch: 'develop', tags: ['frontend', 'code', 'public'] },
      miniprogram: { path: 'workspace/miniprogram', url: 'https://github.com/StuHelper/stuhelper-miniprogram.git', branch: 'develop', tags: ['miniprogram', 'code', 'public'] },
    },
  }));
  fs.writeFileSync(path.join(directory, 'architecture/modules.yaml'), YAML.stringify({
    schema_version: 2,
    modules: [],
    applications: [
      { id: 'web', repository: 'StuHelper/stuhelper-web', specifications: ['docs/spec/native-clients.md'], scenario_tests: { 'CLIENT-01': ['tests/ok.test.ts#ok'] } },
      { id: 'admin', repository: 'StuHelper/stuhelper-admin', specifications: ['docs/spec/native-clients.md'], scenario_tests: { 'CLIENT-01': ['tests/ok.test.ts#ok'] } },
      { id: 'miniprogram', repository: 'StuHelper/stuhelper-miniprogram', specifications: ['docs/spec/native-clients.md'], scenario_tests: { 'CLIENT-01': ['tests/ok.test.ts#ok'] } },
    ],
    operations: [],
  }));

  // Matching pins with no local contracts/ pass.
  contracts(directory, ['web', 'admin', 'miniprogram']);

  // Any local contracts/ directory on a client must be rejected.
  fs.mkdirSync(path.join(webDir, 'contracts'), { recursive: true });
  assert.throws(() => contracts(directory, ['web', 'admin', 'miniprogram']), /local contracts\/ directory is forbidden/);
  fs.rmSync(path.join(webDir, 'contracts'), { recursive: true, force: true });

  // Narrowed --scope must still reject a checked-out third client (admin) with local contracts/ or divergent SDK pin.
  fs.mkdirSync(path.join(adminDir, 'contracts'), { recursive: true });
  assert.throws(() => contracts(directory, ['web', 'miniprogram']), /admin: local contracts\/ directory is forbidden/);
  fs.rmSync(path.join(adminDir, 'contracts'), { recursive: true, force: true });

  makeClient('admin', shaB);
  assert.throws(() => contracts(directory, ['web', 'miniprogram']), /exact same @stuhelper\/sdk spec/);
  makeClient('admin', shaA);

  // Divergent @stuhelper/sdk pins across clients must be rejected.
  makeClient('miniprogram', shaB);
  assert.throws(() => contracts(directory, ['web', 'admin', 'miniprogram']), /exact same @stuhelper\/sdk spec/);
  // Also reject local contracts/ on miniprogram.
  makeClient('miniprogram', shaA);
  fs.mkdirSync(path.join(mpDir, 'contracts'), { recursive: true });
  assert.throws(() => contracts(directory, ['web', 'admin', 'miniprogram']), /local contracts\/ directory is forbidden/);
});

test('ops-db command builds backend business-migrate with GOWORK=off and runs ops database check', t => {
  assert.deepEqual(parseCommand(['ops-db']), { command: 'ops-db', write: false });
  assert.throws(() => parseCommand(['ops-db', '--write']), /Only snapshot and toolchains accept --write/);

  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'stuhelper-ops-db-test-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  fs.mkdirSync(path.join(directory, 'architecture'), { recursive: true });
  fs.writeFileSync(path.join(directory, 'architecture/toolchains.yaml'), YAML.stringify({ postgresql: 18 }));
  fs.writeFileSync(path.join(directory, 'mani.yaml'), YAML.stringify({
    projects: {
      backend: { path: 'workspace/backend', url: 'https://github.com/StuHelper/stuhelper-backend.git', branch: 'develop' },
      ops: { path: 'workspace/ops', url: 'https://github.com/StuHelper/stuhelper-ops.git', branch: 'develop' },
    },
  }));
  assert.throws(() => opsDatabase(directory), /Missing checked-out workspace\/backend/);

  fs.mkdirSync(path.join(directory, 'workspace/backend'), { recursive: true });
  fs.writeFileSync(path.join(directory, 'workspace/backend/go.mod'), 'module example.test/backend\n');
  fs.mkdirSync(path.join(directory, 'workspace/ops/scripts'), { recursive: true });
  fs.writeFileSync(path.join(directory, 'workspace/ops/scripts/check-stuhelper-database.py'), 'print("ok")\n');
  const fakePgBin = path.join(directory, 'pgbin');
  fs.mkdirSync(fakePgBin, { recursive: true });
  fs.writeFileSync(path.join(fakePgBin, 'initdb'), '');

  const priorPgBin = process.env.STUHELPER_TEST_PG_BIN;
  process.env.STUHELPER_TEST_PG_BIN = fakePgBin;
  t.after(() => {
    if (priorPgBin === undefined) delete process.env.STUHELPER_TEST_PG_BIN;
    else process.env.STUHELPER_TEST_PG_BIN = priorPgBin;
  });

  const calls = [];
  opsDatabase(directory, (cmd, args, opts) => {
    calls.push({ cmd, args, opts });
  });
  assert.equal(calls.length, 2);
  assert.equal(calls[0].cmd, 'go');
  assert.equal(calls[0].opts.env.GOWORK, 'off');
  assert.equal(calls[0].args[0], 'build');
  assert.equal(calls[0].args.at(-1), './cmd/business-migrate');
  assert.equal(calls[1].cmd, 'python3');
  assert.match(calls[1].args[0], /check-stuhelper-database\.py$/);
  assert.equal(calls[1].args[2], fakePgBin);
  assert.equal(calls[1].args[4], calls[0].args[3]);
});
