import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { pathToFileURL } from 'node:url'
export const tiers = {
  admin: ['zh-CN', 'en-US'],
  user: ['zh-CN', 'zh-TW', 'en-US', 'fr-FR', 'ru-RU', 'ja-JP', 'ko-KR', 'es-ES', 'ar-EG'],
}
export const root = 'packages/i18n/locales'
export const read = (file) => JSON.parse(readFileSync(file, 'utf8'))
export function diff(compare = false) {
  const changes = []
  for (const [tier, locales] of Object.entries(tiers)) {
    const base = root + '/' + tier + '/zh-CN'
    for (const file of readdirSync(base)) {
      const source = read(base + '/' + file)
      const prior = compare
        ? spawnSync('git', ['show', 'HEAD:' + base + '/' + file], { encoding: 'utf8' })
        : null
      const previous = prior?.status === 0 ? JSON.parse(prior.stdout) : {}
      for (const locale of locales.slice(1)) {
        const target = root + '/' + tier + '/' + locale + '/' + file
        const translated = existsSync(target) ? read(target) : {}
        for (const key of new Set([...Object.keys(source), ...Object.keys(translated)])) {
          const zh = source[key],
            value = translated[key]
          const tokens = (s) =>
            s
              ?.match(/\{[^}]+\}/g)
              ?.sort()
              .join() ?? ''
          const changed = key in previous && previous[key] !== zh
          if (changed || !zh || !value || tokens(zh) !== tokens(value))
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
if (import.meta.url === pathToFileURL(process.argv[1]).href)
  console.log(JSON.stringify(diff(true), null, 2))
