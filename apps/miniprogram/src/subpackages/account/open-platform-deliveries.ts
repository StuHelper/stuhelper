import type { View } from '../../runtime/page'
import type { Schema } from '../../runtime/session'
import { displayTime, privateApi } from './open-platform'

type Delivery = Schema['WebhookDelivery']

export function deliveries(v: View) {
  const { signal } = v
  let timer: ReturnType<typeof setTimeout> | undefined
  let generation = 0
  let polls = 0
  const pending = (row: Delivery) => row.status === 'pending' || row.status === 'retrying'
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
    const cursor = more ? next : undefined
    const active = new Set(rows.filter(pending).map((r) => r.id))
    const fresh = new Map((more || poll ? rows : []).map((r) => [r.id, r]))
    const { data } = await privateApi().GET(
      '/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/deliveries',
      { signal, params: { path: requested, query: { cursor, limit: 20 } } },
    )
    if (token !== generation || signal.aborted) return
    const received = data!.items.filter(
      (row) => row.app_id === requested.id && row.webhook_id === requested.webhook_id,
    )
    for (const row of received) if (!poll || active.has(row.id)) fresh.set(row.id, row)
    if (!poll) next = data!.next_cursor !== cursor ? data!.next_cursor : undefined
    rows = [...fresh.values()]
    project()
    if (polls < 10 && rows.some(pending)) {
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
