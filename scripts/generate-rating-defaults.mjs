import { readFileSync, writeFileSync } from 'node:fs'

const texts = {}
for (const locale of ['zh-CN', 'en-US', 'ja-JP', 'ko-KR', 'fr-FR', 'es-ES', 'ru-RU', 'ar-EG']) {
  const dict = JSON.parse(readFileSync(`packages/i18n/locales/user/${locale}/academic.json`, 'utf8'))
  for (const field of ['recommendation', 'quality', 'difficulty', 'workload', 'grading']) {
    for (let i = 0; i <= 5; i++) {
      const value = dict[`academic.ratings.${field}.level${i}`]
      if (!value?.trim()) throw new Error(`Missing rating: ${locale}/${field}/${i}`)
      texts[`${locale}.${field}.${i}`] = value
    }
  }
}
writeFileSync('backend/internal/domains/reviews/rating-defaults.gen.json', JSON.stringify(texts, null, 2) + '\n')
