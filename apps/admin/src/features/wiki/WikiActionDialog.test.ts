// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import { deferred } from '../../../../../packages/test-utils/deferred'
import type { WikiPage } from './api'
import WikiActionDialog from './WikiActionDialog.vue'

// Keep the real form and shared client. Playwright covers the modal portal.
vi.mock('ant-design-vue', async (original) => ({
  ...await original<typeof import('ant-design-vue')>(),
  Modal: defineComponent({
    inheritAttrs: false,
    setup(_, { slots, attrs }) {
      return () => h('section', { onCancel: attrs.onCancel }, slots.default?.())
    },
  }),
}))
const page: WikiPage = {
  id: 'page', school: 'east', short_code: '1234567890', revision: 7, state: 'removed',
  ai_hold: true, campus: '', section_id: 'section', protection: 'open',
  visible_descendants: 0, visible_direct_children: 0,
  revisions: [{
    id: 'version', version_no: 2, title: 'Article', origin: 'import',
    published_at: '2026-01-01T12:00:00Z', suppressed: true,
  }],
}
const user = {
  id: 'operator', username: 'operator', display_name: 'Reviewer', is_super_admin: false,
  grants: [], permissions: ['wiki.moderate'], consent_required: false, closure_effective_at: null,
}
const content = '<script>private historical text</script>'
let stop: () => void
afterEach(() => {
  stop?.()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  vi.unstubAllGlobals()
})
function mount(action: 'history' | 'rollback' = 'history') {
  const open = ref(true)
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(user, rt.csrf())
    return () => open.value ? h(WikiActionDialog, {
      page, action, revision: page.revisions[0], impact: '',
      onClose: () => (open.value = false),
    }) : null
  })
  const pending = deferred<Response>()
  const send = vi.fn<(request: Request) => Promise<Response>>(() => pending.promise)
  vi.stubGlobal('fetch', send)
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const host = document.createElement('div')
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'wiki.title' } }], messages, {})
  app.mount(host)
  stop = () => app.unmount()
  const submit = () => host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  async function read() {
    const reason = host.querySelector<HTMLInputElement>('[name=reason]')!
    reason.value = 'audit reason'
    reason.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    submit()
    await vi.waitFor(() => expect(send).toHaveBeenCalledOnce())
    return send.mock.calls[0][0]
  }
  function respond() {
    pending.resolve(Response.json({
      markdown: content, revision: page.revisions[0], suppressed: true,
    }, { headers: { 'Cache-Control': 'no-store' } }))
  }
  return { host, rt, submit, read, respond, send }
}

it('requires a reason for a delegated moderator, never caches the response, and clears it on account switch', async () => {
  const { host, rt, submit, read, respond, send } = mount()
  submit()
  await nextTick()
  expect(send).not.toHaveBeenCalled()
  const request = await read()
  expect(new URL(request.url).pathname).toBe('/api/v1/admin/schools/east/wiki/pages/1234567890/history-access')
  expect(request.headers.get('Idempotency-Key')).toBeTruthy()
  expect(await request.json()).toEqual({ reason: 'audit reason', revision_id: 'version' })
  respond()
  await vi.waitFor(() => expect(host.querySelector('pre')?.textContent).toBe(content))
  expect(host.querySelector('script')).toBeNull()
  expect(rt.client.getQueryCache().getAll()).toHaveLength(0)
  expect(rt.client.getMutationCache().getAll()).toHaveLength(0)
  expect(rt.http.cache.size).toBe(0)
  rt.confirmSession({ ...user, id: 'next' }, rt.csrf())
  await nextTick()
  expect(host.textContent).toBe('')
})

it('cancels a restricted read on dismissal and discards a late response', async () => {
  const { host, read, respond } = mount()
  const request = await read()
  host.querySelector('section')!.dispatchEvent(new Event('cancel'))
  await nextTick()
  expect(request.signal.aborted).toBe(true)
  respond()
  await nextTick()
  expect(host.querySelector('section')).toBeNull()
  expect(host.textContent).toBe('')
})

it('binds exact rollback to the selected revision and page lock with a fresh key', async () => {
  const { host, read, submit, send } = mount('rollback')
  submit()
  expect(send).not.toHaveBeenCalled()
  const input = host.querySelector<HTMLInputElement>('[name=summary]')!
  input.value = 'restore exact version'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  const request = await read()
  expect(request.url).toMatch(/\/rollbacks$/)
  expect(request.headers.get('Idempotency-Key')).toBeTruthy()
  expect(await request.json()).toEqual({
    expected_page_revision: 7, target_revision_id: 'version', summary: input.value, reason: 'audit reason',
  })
})
