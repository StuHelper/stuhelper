import { onClear, session } from '../runtime/session'

type Visit = { school: string; kind: string; code: string; title: string }
let recent: Visit[] = []
onClear(() => {
  recent = []
})

// Unlike the durable course history, this small list includes teachers and
// only lives until this foreground session or its school scope is cleared.
export function recordCampusVisit(visit: Visit) {
  if (
    !session.foreground ||
    !session.principal ||
    session.principal.consent_required ||
    !session.capabilities.includes('catalog') ||
    !visit.title ||
    !visit.school ||
    !['course', 'teacher'].includes(visit.kind) ||
    !/^[1-9]\d{9}$/.test(visit.code)
  )
    return
  recent = [
    visit,
    ...recent.filter(
      (row) => row.kind !== visit.kind || row.code !== visit.code || row.school !== visit.school,
    ),
  ].slice(0, 6)
}

export function campusVisits(school: string) {
  if (!session.foreground || !session.principal || !session.capabilities.includes('catalog'))
    return []
  return recent
    .filter((row) => row.school === school)
    .map((row) => ({ ...row, key: row.kind + row.code }))
}
