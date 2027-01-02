import { computed, reactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useFilter } from '../../shared/scope'
import {
  useDirectModeration,
  useModerationPages,
  type AdminEntry,
  type ModerationFilter,
  type Task,
} from './api'

export const taskStates = ['waiting', 'decided', 'failed']

export function useModerationRows(mode: 'queue' | 'content') {
  const route = useRoute()
  const router = useRouter()
  const queue = mode === 'queue'
  const adapter = useDirectModeration()
  const selection = useFilter(queue ? undefined : adapter.module)
  const scope = computed(() => ({
    allSchools: queue && selection.value.school === '*',
    school: selection.value.school === '*' ? '' : selection.value.school,
    campus: selection.value.campus === '*' ? undefined : selection.value.campus,
    group_id: queue && selection.value.module === 'wiki' && selection.value.group_id.startsWith('wiki.')
      ? selection.value.group_id : undefined,
    module: queue && selection.value.module !== '*' ? selection.value.module : undefined,
  }))
  function parse(): ModerationFilter {
    const { state, content_kind, category, q, root_id, anonymous_seq } = route.query
    const states = queue ? taskStates : adapter.states
    const kinds = queue ? (typeof content_kind === 'string' ? [content_kind] : []) : adapter.kinds
    return {
      thread: !queue && adapter.module === 'reviews' && typeof root_id === 'string' &&
        typeof anonymous_seq === 'string' && /^\d+$/.test(anonymous_seq)
        ? { root_id, anonymous_seq: Number(anonymous_seq) } : undefined,
      module: scope.value.module ?? '',
      group_id: scope.value.group_id ?? '',
      state: states.find((x) => x === state) ?? (queue && state !== 'all' ? 'waiting' : ''),
      content_kind: kinds.find((x) => x === content_kind) ?? '',
      category: queue && typeof category === 'string' ? category.trim() : '',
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
      group_id: queue && mod === 'wiki' ? filters.group_id || '*' : undefined,
      module: queue ? mod || '*' : route.query.module,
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
