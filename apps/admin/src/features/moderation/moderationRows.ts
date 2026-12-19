import { computed, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useFilter } from '../../shared/scope'
import { useModerationPages, type AdminEntry, type ModerationFilter, type Task } from './api'
import { violationCategories } from './violationCategories'

export const taskKinds = [
  'review',
  'review_reply',
  'review_append',
  'review_report',
  'review_edit_request',
  'review_delete_request',
  'review_appeal',
]
export const entryKinds = ['course', 'mentor', 'reply']
export const taskStates = ['waiting', 'decided', 'failed']
export const entryStates = ['pending', 'published', 'flagged', 'hidden', 'removed', 'withdrawn']

export function useModerationRows(mode: 'queue' | 'content') {
  const route = useRoute()
  const router = useRouter()
  const queue = mode === 'queue'
  const selection = useFilter(queue ? undefined : 'reviews')
  const scope = computed(() => ({
    school: selection.value.school === '*' ? '' : selection.value.school,
    campus: selection.value.campus === '*' ? undefined : selection.value.campus,
    module:
      queue && typeof route.query.module === 'string' && route.query.module.trim()
        ? route.query.module.trim()
        : queue && selection.value.module !== '*'
          ? selection.value.module
          : undefined,
  }))
  function parse(): ModerationFilter {
    const { module: mod, state, content_kind, category, q } = route.query
    const states = queue ? taskStates : entryStates
    const kinds = queue ? taskKinds : entryKinds
    return {
      module: queue && typeof mod === 'string' ? mod.trim() : '',
      state: states.find((x) => x === state) ?? (queue && state !== 'all' ? 'waiting' : ''),
      content_kind: kinds.find((x) => x === content_kind) ?? '',
      category: queue ? (violationCategories.find((x) => x === category) ?? '') : '',
      q: typeof q === 'string' ? q.trim().slice(0, 160) : '',
    }
  }
  const applied = computed(parse)
  const filters = reactive(parse())
  watch(applied, (value) => Object.assign(filters, value))
  const rows = useModerationPages(
    mode,
    () => scope.value,
    () => applied.value,
  )
  const items = computed(() => rows.data.value?.pages.flatMap((page) => page.items) ?? [])
  const tasks = computed(() => items.value.filter((row): row is Task => 'ticket_no' in row))
  const entries = computed(() =>
    items.value.filter((row): row is AdminEntry => 'short_code' in row),
  )
  async function submit() {
    const { module: mod, state, content_kind, category, q } = filters
    const query = {
      ...route.query,
      module: queue ? mod || undefined : route.query.module,
      state: queue ? (state === 'waiting' ? undefined : state || 'all') : state || undefined,
      content_kind: content_kind || undefined,
      category: category || undefined,
      q: q.trim() || undefined,
      selected: undefined,
    }
    const same = JSON.stringify(applied.value) === JSON.stringify({ ...filters, q: q.trim() })
    await router.replace({ query })
    if (same) await rows.refetch()
  }
  return { scope, rows, items, tasks, entries, filters, applied, submit }
}
