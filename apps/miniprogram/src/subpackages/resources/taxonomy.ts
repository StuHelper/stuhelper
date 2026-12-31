import { HttpError } from '@stuhelper/client-core'
import { api } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'

export type Option = { value: string; label: string }
type Node = Schema['TaxonomyItem']
export function label(names: Record<string, string>) {
  return names[ui.loadedLocale] || names['en-US'] || names['zh-CN'] || ''
}
export const option = (value: string, label: string): Option => ({ value, label })
export const all = () => option('', t('common.all'))
export const unset = () => option('', t('common.notSpecified'))
export function categories(meta?: Schema['Meta']) {
  return (meta?.categories ?? [])
    .filter((c) => c.id && c.status === 'active')
    .map((c) => option(c.id!, label(c.names) || c.slug || c.id!))
}

export function directoryOptions(nodes: Node[], course: string) {
  const children = new Map<string, Node[]>()
  for (const row of nodes) {
    if (!row.id || row.status !== 'active' || (row.course_id && row.course_id !== course)) continue
    const parent = row.parent_id || ''
    if (!children.has(parent)) children.set(parent, [])
    children.get(parent)!.push(row)
  }
  const result: Option[] = []
  const seen = new Set<string>()
  const stack = [{ id: '', prefix: '' }]
  while (stack.length) {
    const { id, prefix } = stack.pop()!
    if (seen.has(id)) continue
    seen.add(id)
    if (id) result.push(option(id, prefix))
    const rows = children.get(id) ?? []
    for (let i = rows.length - 1; i >= 0; i--) {
      const row = rows[i]
      stack.push({
        id: row.id!,
        prefix: [prefix, label(row.names) || row.slug || row.id].filter(Boolean).join(' / '),
      })
    }
  }
  return result
}

export async function resourceOptions(v: View) {
  const { data } = await api().GET('/api/v1/schools/{school}/resources/meta', {
    params: { path: { school: v.school } },
    signal: v.signal,
  })
  v.signal.throwIfAborted()
  if (!data) throw new HttpError(400, 'invalid')
  return data
}

export function associations(v: View, editing = false) {
  let course: Schema['CourseItem'] | undefined
  let courses: Schema['CourseItem'][] = []
  let submitted = '', next: string | undefined
  let folders: Node[] = []
  const choice = (row: { id: string; name: string }) => option(row.id, row.name)
  function project() {
    const values = courses.map(choice)
    if (course && !values.some((x) => x.value === course!.id)) values.unshift(choice(course))
    v.set({
      moreCourses: !!next,
      courses: editing ? values : [all(), ...values],
      courseName: course?.name ?? v.form.course,
      directories: [editing ? unset() : all(), ...directoryOptions(folders, v.form.course)],
      teachers: [unset(), ...(course?.teachers ?? []).map(choice)],
    })
  }
  async function search(selected = false, more = false) {
    const q = (v.form.courseQuery ?? '').trim()
    more = more && q === submitted
    if (more && !next) return
    const id = selected ? v.form.course : undefined
    const { data } = await api().GET('/api/v1/schools/{school}/courses', {
      params: {
        path: { school: v.school },
        query: { id, q: id ? undefined : q || undefined, cursor: more ? next : undefined, limit: 20 },
      },
      signal: v.signal,
    })
    v.signal.throwIfAborted()
    submitted = q
    next = id ? undefined : data?.next_cursor
    courses = [...(more ? courses : []), ...(data?.items ?? [])]
    if (id) course = courses.find((item) => item.id === id)
    project()
  }
  async function change(initial = false) {
    if (!initial) v.fill({ directory: '', teacher: '' })
    const id = v.form.course
    folders = []
    course = courses.find((item) => item.id === id)
    project()
    if (!id) return
    if (!course) await search(true)
    const { data } = await api().GET('/api/v1/schools/{school}/resources/directories', {
      params: { path: { school: v.school }, query: { course_id: id } },
      signal: v.signal,
    })
    v.signal.throwIfAborted()
    folders = data ?? []
    if (
      v.form.directory &&
      !directoryOptions(folders, id).some((d) => d.value === v.form.directory)
    ) {
      if (!editing || !v.query.code) v.fill({ directory: '' })
    }
    project()
  }
  return { project, search: () => search(), more: () => search(false, true), change }
}

export function attributes(fields: Schema['AttributeField'][], form: Record<string, string>) {
  const result: Record<string, string | number> = {}
  for (const field of fields) {
    const raw = form['attr_' + field.key] ?? ''
    if (raw === '') continue
    if (field.type === 'integer') {
      if (!/^-?\d+$/.test(raw) || Math.abs(Number(raw)) > 1e12) throw new HttpError(400, 'invalid')
      result[field.key] = Number(raw)
    } else {
      if (
        (field.type === 'choice' && !field.choices?.includes(raw)) ||
        new TextEncoder().encode(raw).length > 500
      )
        throw new HttpError(400, 'invalid')
      result[field.key] = raw
    }
  }
  return result
}

export function resourceTags(raw: string) {
  const tags = new Map<string, string>()
  for (const item of raw.split(/[,\uFF0C\n]/u)) {
    const value = item.trim()
    if (!value || tags.has(value.toLowerCase())) continue
    if ([...value].length > 64 || tags.size === 20) throw new HttpError(400, 'invalid')
    tags.set(value.toLowerCase(), value)
  }
  return [...tags.values()]
}
