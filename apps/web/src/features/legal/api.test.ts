// @vitest-environment jsdom
import { defineComponent, h, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell } from '@stuhelper/vue-core'
import { usePublicLegalDocument } from './api'

it('skips fetching when slug is empty and fetches once a slug is provided', async () => {
  const slug = ref('')
  const requests: string[] = []
  vi.stubGlobal('fetch', async (request: Request) => {
    const pathname = new URL(request.url).pathname
    requests.push(pathname)
    return Response.json({
      slug: 'review-faq',
      version: 'v1',
      status: 'published',
      title: 'Review FAQ',
      html: '<p>Rules</p>',
      digest: 'a'.repeat(64),
      effective_date: '2026-03-01',
      require_reread: true,
      fallback: false,
      locale: 'zh-CN',
    })
  })
  const root = defineComponent(() => {
    const doc = usePublicLegalDocument(() => slug.value)
    return () => h('div', doc.data.value?.title ?? '')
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
    await new Promise((resolve) => setTimeout(resolve, 25))
    expect(requests).toEqual([])
    slug.value = 'review-faq'
    await vi.waitFor(() => expect(host.textContent).toBe('Review FAQ'))
    expect(requests).toEqual(['/api/v1/legal/documents/review-faq'])
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
