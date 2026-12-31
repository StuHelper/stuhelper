import { retryable } from '../../runtime/http'
import { options, type View } from '../../runtime/page'
import { t } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'

export function tags(text: string, count: number, length: number) {
  const items: string[] = []
  for (const piece of (text || '').split(/[,，\n]/u)) {
    const item = piece.trim()
    if (!item || items.some((existing) => existing.toLowerCase() === item.toLowerCase())) continue
    if (items.length >= count || [...item].length > length) return
    items.push(item)
  }
  return items
}

export function numberIn(input: string, min: number, max: number) {
  const value = Number(input)
  if (/^\d+$/.test(input) && Number.isSafeInteger(value) && value >= min && value <= max)
    return value
}

export const writes = (v: View) => retryable(v.signal)

export const campuses = (school: string) =>
  session.schools.find((s) => s.slug === school)?.campuses ?? []
export const schoolChoices = (school: string, filter = false) => [
  { value: '', label: t(filter ? 'common.all' : 'common.notSpecified') },
  ...campuses(school).map((c) => ({ value: filter ? c.slug : c.id, label: c.name })),
]
const kinds = ['study', 'club', 'course', 'project', 'interest'] as const
const modes = ['open', 'approval', 'invite_only'] as const
const visibilities = ['school', 'members_only'] as const
export const groupKind = (value: string) => kinds.find((k) => k === value)
export const groupOptions = () => ({
  kinds: options('groups.kinds.', kinds),
  modes: options('groups.joinModes.', modes),
  visibility: options('groups.visibilities.', visibilities),
})

export function groupForm(v: View, group?: Schema['Group']) {
  v.fill({
    name: group?.name ?? '',
    description: group?.description ?? '',
    tags: group?.tags.join(', ') ?? '',
    limit: String(group?.member_limit ?? 200),
    kind: group?.kind ?? 'study',
    mode: group?.visibility === 'members_only' ? 'invite_only' : (group?.join_mode ?? 'open'),
    visibility: group?.visibility ?? 'school',
    campusId: '',
  })
}

export function groupBody(v: View, count = 0): Schema['CreateGroupBody'] | undefined {
  const f = v.form
  const kind = groupKind(f.kind)
  const visibility = visibilities.find((k) => k === f.visibility)
  const join_mode = visibility === 'members_only' ? 'invite_only' : modes.find((k) => k === f.mode)
  const name = f.name.trim(),
    description = f.description.trim()
  const member_limit = numberIn(f.limit, Math.max(count, 2), 2000)
  const values = tags(f.tags, 6, 32)
  if (
    !kind ||
    !join_mode ||
    !visibility ||
    !values ||
    !member_limit ||
    [...name].length < 2 ||
    [...name].length > 80 ||
    [...description].length > 2000
  )
    return
  return { name, description, kind, join_mode, visibility, member_limit, tags: values }
}
