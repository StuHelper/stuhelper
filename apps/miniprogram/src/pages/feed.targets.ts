import { HttpError } from '@stuhelper/client-core'
import { miniProgramExtensions } from '../runtime/extensions'
import { api } from '../runtime/http'
import { t } from '../runtime/i18n'
import type { View } from '../runtime/page'
import { has } from '../runtime/routes'
import type { Schema } from '../runtime/session'

type Target = { id: string; name: string }
type Spec = Schema['CommunityChannelSpec']
export type Zone = Schema['NewPost']['zone']
const base: Record<Zone, string[]> = {
  square: ['course', 'resource', 'campus', 'market', 'team'],
  mutual_aid: ['errand', 'agency'],
}
export const zones = Object.keys(base) as Zone[]
export function channels(specs: Spec[], zone: string) {
  const choices = new Map<string, string>()
  for (const key of zones) {
    if (zone && zone !== key) continue
    for (const ch of base[key]) choices.set(ch, t('community.' + ch))
  }
  for (const item of specs)
    if (!zone || zone === item.zone)
      choices.set(item.channel, t(item.label_key || 'community.' + item.channel))
  return Array.from(choices, ([value, label]) => ({ value, label }))
}
function provider(kind: string) {
  return miniProgramExtensions().find(
    (e) => e.communityTargets && Object.hasOwn(e.communityTargets, kind),
  )?.communityTargets?.[kind]
}
function kinds(specs: Spec[], zone: string) {
  return new Set([
    ...(has('catalog') ? ['course', 'teacher'] : []),
    ...(has('resources') ? ['resource'] : []),
    ...specs.filter((s) => !zone || zone === s.zone).flatMap((s) => s.linked_kinds ?? []),
  ])
}
async function targets(
  v: View,
  kind: string,
  query: { id?: string; q?: string },
): Promise<Target[]> {
  const { school, signal } = v
  signal.throwIfAborted()
  if (!school) return []
  const params = { path: { school }, query: { ...query, limit: query.id ? 1 : 20 } }
  if (kind === 'course' && has('catalog'))
    return (
      await api().GET('/api/v1/schools/{school}/courses', { signal, params })
    ).data!.items.map(({ id, name }) => ({ id, name }))
  if (kind === 'teacher' && has('catalog'))
    return (
      await api().GET('/api/v1/schools/{school}/teachers', { signal, params })
    ).data!.items.map(({ id, name }) => ({ id, name }))
  if (kind === 'resource' && has('resources'))
    return (
      await api().GET('/api/v1/schools/{school}/resources', { signal, params })
    ).data!.items.map((r) => ({ id: r.id, name: r.version.title }))
  return (await provider(kind)?.search(school, query, signal)) ?? []
}

export function targetPicker(v: View, getSpecs: () => Spec[], change?: () => Promise<void>) {
  let rows: Target[] = []
  let searchRevision = 0
  const allowed = (kind: string) => kinds(getSpecs(), v.form.zone).has(kind)
  const searchable = (kind: string) =>
    ['teacher', 'course', 'resource'].includes(kind) || !!provider(kind)
  function project() {
    const { linkedKind, linkedId } = v.form
    const choices = [...kinds(getSpecs(), v.form.zone)].filter(searchable)
    if (linkedKind && linkedId && !choices.includes(linkedKind)) choices.push(linkedKind)
    v.set({
      linkedKinds: [
        { value: '', label: t('common.notSpecified') },
        ...choices.map((value) => ({
          value,
          label: t(
            provider(value)?.labelKey ||
              (searchable(value) ? 'search.kinds.' + value : 'community.link'),
          ),
        })),
      ],
      canSearch: !!linkedKind && searchable(linkedKind) && allowed(linkedKind),
      targets: rows,
    })
  }
  function reset(kind = '') {
    searchRevision++
    rows = []
    v.fill({ linkedKind: kind, linkedId: '', targetQuery: '', targetName: '' })
    v.set({ searched: false, lookupError: false })
    project()
  }
  async function restore(kind: string, id: string, name = '') {
    reset(kind)
    if (!kind || !id) return
    v.fill({ linkedId: id, targetName: name })
    project()
    if (!name && searchable(kind) && allowed(kind)) {
      try {
        const result = await targets(v, kind, { id })
        v.signal.throwIfAborted()
        v.fill({ targetName: result.find((r) => r.id === id)?.name || '' })
      } catch (error) {
        if (v.signal.aborted || (error instanceof HttpError && [401, 403].includes(error.status)))
          throw error
        // The author must still be able to unlink a removed resource.
        v.set({ lookupError: true })
      }
    }
  }
  return {
    allowed,
    project,
    reset,
    restore,
    actions: {
      retryLookup() {
        return restore(v.form.linkedKind, v.form.linkedId)
      },
      linkKind({ value }: Record<string, string>) {
        const kind = value ?? v.form.linkedKind
        reset(allowed(kind) && searchable(kind) ? kind : '')
        return change?.()
      },
      async searchTargets() {
        const { linkedKind: kind, targetQuery } = v.form
        if (!allowed(kind) || !searchable(kind)) return
        rows = []
        v.set({ targets: [], searched: false, lookupError: false })
        const revision = ++searchRevision
        const result = await targets(v, kind, { q: targetQuery.trim() || undefined })
        v.signal.throwIfAborted()
        if (revision !== searchRevision) return
        rows = result
        v.set({ targets: rows, searched: true })
      },
      chooseTarget({ id }: Record<string, string>) {
        const selected = rows.find((r) => r.id === id)
        if (!selected) return
        v.fill({ linkedId: id, targetName: selected.name })
        rows = []
        v.set({ targets: [], searched: false, lookupError: false })
        return change?.()
      },
    },
  }
}
