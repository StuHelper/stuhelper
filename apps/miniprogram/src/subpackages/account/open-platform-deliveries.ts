import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { displayTime, privateApi } from './open-platform'

type Delivery = Schema['WebhookDelivery']

export function deliveries(v: View) {
  const { signal } = v
  let timer: ReturnType<typeof setTimeout> | undefined
  let generation = 0
  let polls = 0
  let pages = 0
  let rows: Delivery[] = []
  let next: string | undefined
  let path: { id: string; webhook_id: string } | undefined

  function stop() {
    generation++
    clearTimeout(timer)
    timer = undefined
  }
  function close() {
    stop()
    path = next = undefined
    rows = []
    pages = 0
  }
  signal.addEventListener('abort', close)

  function project() {
    v.set({
      items: rows.map((item) => ({ ...item, created: displayTime(item.created_at) })),
      more: !!next,
      pollError: false,
    })
  }

  async function load(more = false, poll = false) {
    if (!path || (more && !next)) return
    stop()
    const token = generation
    if (!more && !poll) polls = 0
    const requested = path
    let pageCount = more ? pages : 0
    let cursor = more ? next : undefined
    const fresh = more ? rows.slice() : []
    // Refresh the loaded window, without discarding older records while scrolling.
    do {
      const { data } = await privateApi().GET(
        '/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/deliveries',
        {
          signal,
          params: { path: requested, query: { cursor, limit: 20 } },
        },
      )
      if (token !== generation || signal.aborted) return
      pageCount++
      fresh.push(
        ...data!.items.filter(
          (r) => r.app_id === requested.id && r.webhook_id === requested.webhook_id,
        ),
      )
      if (!data!.next_cursor || cursor === data!.next_cursor) {
        cursor = undefined
        break
      }
      cursor = data!.next_cursor
    } while (poll && pageCount < pages)
    pages = pageCount
    rows = fresh
    next = cursor
    project()
    if (polls < 10 && rows.some((r) => r.status === 'pending' || r.status === 'retrying')) {
      timer = setTimeout(() => {
        polls++
        const expected = generation + 1
        void load(false, true).catch(() => {
          if (!signal.aborted && expected === generation) v.set({ pollError: true })
        })
      }, 3000)
    }
  }
  return {
    open(id: string, webhook_id: string) {
      close()
      path = { id, webhook_id }
      return load()
    },
    close,
    load,
    project,
  }
}
