// @vitest-environment jsdom
import { defineComponent, h, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell } from '@stuhelper/vue-core'
import { useQueueSummary } from './api'

it('waits for the school before requesting the moderation summary', async () => {
  const school = ref('')
  const requests: URL[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    requests.push(new URL(request.url))
    return Response.json({ waiting: 3 })
  })
  const root = defineComponent(() => {
    const summary = useQueueSummary(() => ({ school: school.value }))
    return () => h('div', String(summary.data.value?.waiting ?? ''))
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': {} },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    school.value = 'east'
    await vi.waitFor(() => expect(host.textContent).toBe('3'))
    expect(requests.map((url) => url.searchParams.get('school'))).toEqual(['east'])
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
