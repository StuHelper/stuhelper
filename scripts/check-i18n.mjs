import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { diff, read, root, tiers } from './i18n-diff.mjs'
const dynamic = read('packages/i18n/dynamic-i18n-keys.gen.json')
const sources = []
function walk(dir) {
  for (const f of readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', 'dist'].includes(f.name)) continue
    const path = dir + '/' + f.name
    if (f.isDirectory()) walk(path)
    else if (/\.(vue|ts|css)$/.test(path)) {
      const text = readFileSync(path, 'utf8')
      assert(!/\p{Script=Han}/u.test(text), path)
      if (!path.endsWith('.css')) sources.push({ path, text })
    }
  }
}
walk('apps')
walk('packages')
for (const [tier, locales] of Object.entries(tiers)) {
  const dir = root + '/' + tier
  assert.deepEqual(readdirSync(dir).sort(), [...locales].sort())
  const domains =
    tier === 'admin'
      ? [
          'access',
          'audit',
          'catalog',
          'common',
          'community',
          'errors',
          'moderation',
          'permissions',
          'policies',
          'policyCenter',
          'preferences',
          'rbac',
          'resources',
          'shell',
        ]
      : [
          'academic',
          'account',
          'auth',
          'browse',
          'catalog',
          'common',
          'community',
          'consent',
          'errors',
          'favorites',
          'home',
          'me',
          'nav',
          'notifications',
          'portal',
          'privacy',
          'profile',
          'resources',
          'search',
          'security',
          'violation',
        ]
  for (const locale of locales) {
    const path = dir + '/' + locale
    assert.deepEqual(
      readdirSync(path).sort(),
      domains.map((d) => d + '.json'),
    )
    const keys = new Set()
    for (const domain of domains) {
      for (const [k, v] of Object.entries(read(path + '/' + domain + '.json'))) {
        assert(typeof v === 'string' && v.trim() && !keys.has(k), path + ' ' + k)
        keys.add(k)
      }
    }
    const required = [
      ...(tier === 'user'
        ? [
            ...dynamic.notifications,
            'profile.show_avatar',
            'profile.show_bio',
            'profile.show_school',
            'search.kinds.course',
            'search.kinds.teacher',
            'search.kinds.resource',
            'search.kinds.school',
            'search.kinds.post',
          ]
        : ['scope.school', 'scope.campus', 'scope.module', 'scope.group_id']),
      ...dynamic.errors,
      ...dynamic.capabilities,
      ...(tier === 'admin'
        ? [...dynamic.moderation, ...dynamic.policies, ...dynamic.permissions]
        : []),
    ]
    for (const src of sources) {
      if (src.path.startsWith(tier === 'admin' ? 'apps/web/' : 'apps/admin/')) continue
      for (const [, key] of src.text.matchAll(
        /(?:\b(?:t|tr)\(|\b(?:title|tab|shortcut):\s*)['"]([\w.]+)['"]/g,
      ))
        if (!key.endsWith('.')) required.push(key)
    }
    for (const k of required) assert(keys.has(k), path + ' missing ' + k)
  }
  console.log(tier, locales.length, 'locales OK')
}
assert.deepEqual(diff(), [])
console.log('Static, dynamic, placeholder and Han checks passed')
