import type { LocationQuery } from 'vue-router'

const schoolPattern = /^[a-z0-9][a-z0-9-]{1,47}$/
const codePattern = /^[1-9]\d{9}$/

export function wikiPath(school: string, code?: string, slug?: string) {
  if (!schoolPattern.test(school)) return '/wiki'
  const base = `/schools/${school}/wiki`
  if (!code || !codePattern.test(code)) return base
  return base + '/p/' + code + (slug && !['edit', 'history'].includes(slug) && /^[a-z0-9][a-z0-9-]{0,95}$/.test(slug) ? '/' + slug : '')
}

// Accept only identifiers. Neither a title nor free-form feedback should enter browser history.
export function wikiFeedback(query: LocationQuery) {
  const { wikiSchool: school, wikiCode: code, wikiVersion: version } = query
  if (
    query.category === 'suggestion' &&
    typeof school === 'string' && schoolPattern.test(school) &&
    typeof code === 'string' && codePattern.test(code) &&
    typeof version === 'string' && /^[1-9]\d{0,9}$/.test(version)
  ) return { school, code, version }
}
