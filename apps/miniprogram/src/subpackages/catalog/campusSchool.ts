import { go } from '../../runtime/routes'
import { selectSchool, session } from '../../runtime/session'

// Explicitly changing schools invalidates every school-bound view. Re-enter
// through a fresh URL instead of mutating the scope of the current view.
export function campusSchools(school: string) {
  return session.schools
    .filter((s) => s.status === 'active')
    .map((s) => ({ slug: s.slug, name: s.name, selected: s.slug === school }))
}

export function switchCampus(route: 'campusDirectory' | 'schedule', school: string, next: string) {
  if (
    !next ||
    next === school ||
    !session.schools.some((s) => s.slug === next && s.status === 'active')
  )
    return
  selectSchool(next)
  if (session.school === next) go(route, { school: next }, true)
}
