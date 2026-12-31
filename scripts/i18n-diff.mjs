import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
export const tiers = {
  admin: ['zh-CN', 'en-US'],
  user: ['zh-CN', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG'],
}
export const root = 'packages/i18n/locales'
export const read = (file) => JSON.parse(readFileSync(file, 'utf8'))
function git(args) {
  const result = spawnSync('git', args, { encoding: 'utf8', maxBuffer: 16 << 20 })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error('Cannot read translation baseline: ' + result.stderr.trim())
  return result.stdout
}

export function diff(compare = false) {
  const changes = []
  for (const [tier, locales] of Object.entries(tiers)) {
    const base = root + '/' + tier + '/zh-CN'
    const prior = new Set(compare ? git(['ls-tree', '-z', '--name-only', 'HEAD:' + base]).split('\0').filter(Boolean) : [])
    const files = new Set([...prior, ...locales.flatMap(locale => readdirSync(root + '/' + tier + '/' + locale))])
    for (const file of [...files].filter(name => name.endsWith('.json')).sort()) {
      const source = existsSync(base + '/' + file) ? read(base + '/' + file) : {}
      const previous = prior.has(file) ? JSON.parse(git(['show', 'HEAD:' + base + '/' + file])) : {}
      for (const locale of locales.slice(1)) {
        const target = root + '/' + tier + '/' + locale + '/' + file
        const translated = existsSync(target) ? read(target) : {}
        for (const key of new Set([...Object.keys(source), ...Object.keys(translated), ...Object.keys(previous)])) {
          const zh = source[key],
            value = translated[key]
          const tokens = (s) =>
            s
              ?.match(/\{[^}]+\}/g)
              ?.sort()
              .join() ?? ''
          const changed = key in previous && previous[key] !== zh
          if (changed || !zh?.trim() || !value?.trim() || tokens(zh) !== tokens(value))
            changes.push({
              tier,
              locale,
              file,
              key,
              zh,
              value,
              previous: previous[key],
              review: file === 'legal.json' ? 'human' : 'translate',
            })
        }
      }
    }
  }
  return changes
}
if (import.meta.main) console.log(JSON.stringify(diff(true), null, 2))
