// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import CommunityImage from '../community/CommunityImage.vue'
import Preview from './Preview.vue'

it('shows a scoped preview denial without revoking a loaded community image, then clears both on 401', async () => {
  const createObjectURL = vi.fn(() => 'blob:synthetic')
  const revokeObjectURL = vi.fn()
  const url = ref('')
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    return () =>
      h('div', [
        h(CommunityImage, { code: '1234567890', asset: 'abc', lazy: false }),
        url.value &&
          h(Preview, {
            url: url.value,
            file: {
              id: 'f',
              display_name: 'demo',
              size_bytes: 1,
              mime_type: 'image/png',
              sha256: '',
            },
          }),
      ])
  })
  vi.stubGlobal(
    'URL',
    class extends URL {
      static createObjectURL = createObjectURL
      static revokeObjectURL = revokeObjectURL
    },
  )
  vi.stubGlobal('fetch', async (req: Request) => {
    if (req.url.includes('/images/'))
      return new Response('i', { headers: { 'Content-Type': 'image/png' } })
    return new Response(null, { status: req.url.includes('/files/') ? 403 : 401 })
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    { 'zh-CN': { 'community.image': 'photo', 'error.forbidden': 'denied' } },
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() =>
      expect(host.querySelector('img')?.getAttribute('src')).toBe('blob:synthetic'),
    )
    url.value = '/api/v1/resources/1234567890/files/abc/preview'
    await vi.waitFor(() => expect(host.querySelector('[role=status]')?.textContent).toBe('denied'))
    expect(host.querySelector('img')).toBeTruthy()
    expect(revokeObjectURL).not.toHaveBeenCalled()
    await expect(rt.http.api().GET('/api/v1/auth/session')).rejects.toMatchObject({ status: 401 })
    await nextTick()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:synthetic')
    expect(host.querySelector('img')).toBeNull()
    expect(host.querySelector('[role=status]')).toBeNull()
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
