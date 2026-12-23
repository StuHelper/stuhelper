// @vitest-environment jsdom
import { defineComponent, h } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { useMarkRead } from './api'

it.each([200, 404])('does not apply a late %s to another notification session', async (status) => {
  let rt!: ReturnType<typeof useRuntime>
  let mark!: ReturnType<typeof useMarkRead>
  const root = defineComponent(() => {
    rt = useRuntime()
    mark = useMarkRead()
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  const ready = deferred<void>(),
    body = deferred<Response>()
  vi.stubGlobal('fetch', () => {
    ready.resolve()
    return body.promise
  })
  app.mount(document.createElement('div'))
  try {
    const update = mark.mutateAsync('abc')
    await ready.promise
    rt.sessionEpoch.value++
    const key = ['notifications-unread', rt.sessionEpoch.value]
    rt.client.setQueryData(key, { count: 9 })
    const invalidations = vi.spyOn(rt.client, 'invalidateQueries')
    body.resolve(Response.json({ count: 0 }, { status }))
    if (status === 200) await expect(update).rejects.toMatchObject({ name: 'AbortError' })
    else await expect(update).rejects.toMatchObject({ status })
    expect(rt.client.getQueryData(key)).toEqual({ count: 9 })
    expect(invalidations).not.toHaveBeenCalled()
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
it('invalidates list and unread summary on a current-session 404', async () => {
  let rt!: ReturnType<typeof useRuntime>
  let mark!: ReturnType<typeof useMarkRead>
  const root = defineComponent(() => {
    rt = useRuntime()
    mark = useMarkRead()
    return () => h('div')
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  vi.stubGlobal('fetch', async () => new Response(null, { status: 404 }))
  app.mount(document.createElement('div'))
  try {
    const keys = ['notifications-unread', 'notifications-list'].map((name) => [
      name,
      rt.sessionEpoch.value,
      'west',
    ])
    for (const key of keys) rt.client.setQueryData(key, {})
    await expect(mark.mutateAsync('abc')).rejects.toMatchObject({ status: 404 })
    for (const key of keys) expect(rt.client.getQueryState(key)?.isInvalidated).toBe(true)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
