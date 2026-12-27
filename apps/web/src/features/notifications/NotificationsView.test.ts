// @vitest-environment jsdom
import { nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell } from '@stuhelper/vue-core'
import NotificationsView from './NotificationsView.vue'
import type { Notification } from './api'

vi.mock('../account/MeLayout.vue', () => ({ default: () => null }))
vi.mock('../../shared/pageFilters', () => ({ usePageFilters: () => ({ values: filters }) }))
vi.mock('./api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./api')>()),
  useNotificationRoute: () => () => null,
  useNotifications: () => list,
  useUnreadCount: () => summary,
  useMarkRead: () => ({ isPending: marking }),
}))

function counts(interaction: number, review = 0, system = 0, updated?: string) {
  return {
    count: interaction + review + system,
    by_box: { interaction, review, system },
    latest_updated_at: updated,
  }
}
type InboxRow = Pick<Notification, 'box' | 'read_at'>
function page(...boxes: InboxRow['box'][]): { items: InboxRow[] } {
  return { items: boxes.map((box) => ({ box, read_at: null })) }
}
const marking = ref(false)
const filters = ref({ box: 'all' })
const summary = {
  data: ref(counts(0)),
  dataUpdatedAt: ref(1),
  isFetching: ref(false),
  refetch: vi.fn(),
}
const list = {
  data: ref({ pages: [page()] }),
  dataUpdatedAt: ref(2),
  isPending: ref(false),
  isFetching: ref(false),
  hasNextPage: ref(false),
  error: ref(null),
  refetch: vi.fn(),
}

it.each([
  { name: 'already aligned', cached: counts(1), pages: [page('interaction')], calls: 0 },
  { name: 'first arrival', cached: counts(0), pages: [page('review')], calls: 1 },
  {
    name: 'another box arrives',
    cached: counts(1),
    pages: [page('interaction'), page('review')],
    calls: 1,
  },
  { name: 'box changes at equal total', cached: counts(1), pages: [page('system')], calls: 1 },
  {
    name: 'externally read last page',
    cached: counts(1),
    pages: [{ items: [{ box: 'interaction' as const, read_at: '2026-01-01T00:00:00Z' }] }],
    calls: 1,
  },
  {
    name: 'selected box aligned with unread items elsewhere',
    box: 'review',
    switchTo: 'system',
    cached: counts(2, 1),
    pages: [page('review')],
    calls: 0,
  },
  {
    name: 'selected box emptied',
    box: 'review',
    cached: counts(2, 1),
    pages: [page()],
    calls: 1,
  },
  { name: 'externally emptied last page', cached: counts(1, 1), pages: [page()], calls: 1 },
  {
    name: 'unseen pages',
    cached: counts(1, 1),
    pages: [page('interaction')],
    more: true,
    calls: 0,
  },
  {
    name: 'new box on partial page',
    cached: counts(2),
    pages: [page('review')],
    more: true,
    calls: 1,
  },
  { name: 'summary is newer', cached: counts(0), pages: [page('review')], at: 3, calls: 0 },
  { name: 'same timestamp', cached: counts(0), pages: [page('review')], at: 2, calls: 0 },
  { name: 'summary not ready', cached: counts(0), pages: [page('review')], at: 0, calls: 0 },
])(
  'reconciles a stable inbox once per snapshot: $name',
  async ({ cached, pages, calls, more, at, box, switchTo }) => {
    filters.value = { box: box ?? 'all' }
    list.dataUpdatedAt.value = 2
    summary.data.value = cached
    summary.dataUpdatedAt.value = at ?? 1
    summary.refetch.mockClear()
    list.data.value = { pages }
    list.hasNextPage.value = more ?? false
    list.isFetching.value = true
    const app = createShell(
      NotificationsView,
      [{ path: '/', component: NotificationsView, meta: { title: 'common.home' } }],
      { 'zh-CN': { 'notifications.title': 'Notifications' } },
      {},
    )
    try {
      app.mount(document.createElement('div'))
      await nextTick()
      expect(summary.refetch).not.toHaveBeenCalled()
      list.isFetching.value = false
      await nextTick()
      expect(summary.refetch).toHaveBeenCalledTimes(calls)
      // A failed summary fetch can leave the same cached values and timestamp.
      summary.isFetching.value = true
      await nextTick()
      summary.isFetching.value = false
      list.data.value = { pages: [...pages] }
      await nextTick()
      expect(summary.refetch).toHaveBeenCalledTimes(calls)
      if (switchTo) {
        // A filter change alone must not compare the old page with the new box.
        filters.value = { box: switchTo }
        await nextTick()
        expect(summary.refetch).not.toHaveBeenCalled()
      }
      if (calls) {
        list.dataUpdatedAt.value++
        await nextTick()
        expect(summary.refetch).toHaveBeenCalledTimes(2)
      }
    } finally {
      app.unmount()
    }
  },
)

it.each([
  { box: 'interaction', calls: 1 },
  { box: 'system', calls: 0 },
  { box: 'all', calls: 1 },
])('refreshes $box on a newer timestamp only with unread items in view', async ({ box, calls }) => {
  filters.value = { box }
  list.data.value = { pages: [box === 'system' ? page() : page('interaction')] }
  list.isFetching.value = false
  list.refetch.mockClear()
  summary.refetch.mockClear()
  summary.dataUpdatedAt.value = 3
  summary.data.value = counts(1, 0, 0, '2026-01-01T00:00:00Z')
  const app = createShell(
    NotificationsView,
    [{ path: '/', component: NotificationsView, meta: { title: 'common.home' } }],
    { 'zh-CN': { 'notifications.title': 'Notifications' } },
    {},
  )
  try {
    app.mount(document.createElement('div'))
    await nextTick()
    expect(list.refetch).not.toHaveBeenCalled()
    summary.data.value = counts(1, 0, 0, '2026-01-01T00:01:00Z')
    await nextTick()
    expect(list.refetch).toHaveBeenCalledTimes(calls)
    summary.data.value = { ...summary.data.value }
    await nextTick()
    marking.value = true
    summary.data.value = counts(0)
    await nextTick()
    marking.value = false
    await nextTick()
    expect(list.refetch).toHaveBeenCalledTimes(calls)
    expect(summary.refetch).not.toHaveBeenCalled()
  } finally {
    app.unmount()
  }
})
