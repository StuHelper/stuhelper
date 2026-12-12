import assert from 'node:assert/strict';
import { test } from 'node:test';
import { verifyBusinessReceipt } from './check-business.mjs';

const sources = Object.fromEntries(['backend', 'web', 'admin'].map((name, i) =>
  [name, { revision: String(i + 1).repeat(40), dirty: false }]));
import scenarios from './business-scenarios.json' with { type: 'json' };
const receipt = { sources, checks: scenarios.map(scenario => ({scenario, passed: true})) };
const catalog = { Path: 'github.com/StuHelper/stuhelper-catalog', Version: 'v1.0.0', Sum: 'h1:example' };
const build = {
  Path: 'github.com/StuHelper/stuhelper-backend/cmd/backend',
  Settings: [{ Key: 'vcs.revision', Value: sources.backend.revision }, { Key: 'vcs.modified', Value: 'false' }],
  Deps: [catalog],
};

test('business acceptance binds every tested checkout to the receipt and requires passed operations', () => {
  verifyBusinessReceipt(sources, receipt, build, catalog);
  for (const name of Object.keys(sources)) {
    for (const change of [{ dirty: true }, { revision: 'a'.repeat(40) }]) {
      const changed = { ...sources, [name]: { ...sources[name], ...change } };
      assert.throws(() => verifyBusinessReceipt(sources, { ...receipt, sources: changed }, build, catalog), new RegExp(name));
    }
  }
  for (const checks of [[], receipt.checks.slice(1), receipt.checks.map(() => receipt.checks[0]), [{ passed: false }], [{ passed: 'true' }]]) {
    assert.throws(() => verifyBusinessReceipt(sources, { ...receipt, checks }, build, catalog), /checks/);
  }
});

test('business acceptance rejects a stale or dirty binary and a replaced or different Catalog build', () => {
  for (const bad of [
    { Settings: [] },
    { Settings: [build.Settings[0], { Key: 'vcs.modified', Value: 'true' }] },
    { Settings: [{ Key: 'vcs.revision', Value: 'f'.repeat(40) }, build.Settings[1]] },
    { Deps: [] },
    { Deps: [{ ...catalog, Version: 'v1.0.1' }] },
    { Deps: [{ ...catalog, Sum: 'h1:different' }] },
    { Deps: [{ ...catalog, Replace: { Path: '../catalog' } }] },
  ]) {
    assert.throws(() => verifyBusinessReceipt(sources, receipt, { ...build, ...bad }, catalog));
  }
});
