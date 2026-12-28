// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import QuickModerationDrawer from './QuickModerationDrawer.vue'

vi.mock('../../shared/ui/SideDrawer.vue', () => ({
  default: defineComponent((_, { slots }) => () => h('aside', slots.default?.())),
}))
vi.mock('../../shared/ui/AppSelect.vue', () => ({
  default: defineComponent({
    emits: ['update:modelValue'],
    setup(_, { slots, emit }) {
      return () =>
        h(
          'select',
          {
            onChange: (event: Event) =>
              emit('update:modelValue', (event.target as HTMLSelectElement).value),
          },
          slots.default?.(),
        )
    },
  }),
}))

it.each(['community_post_report', 'wiki_report', 'wiki_submit'])('omits the category on dismissal of %s and refreshes the target', async (kind) => {
  const module = kind.startsWith('wiki_') ? 'wiki' : 'community'
  const task = { id: 'task', module, revision: 1, ticket_no: 'T1', content_kind: kind }
  const writes: unknown[] = []
  const close = vi.fn()
  let finish!: (response: Response) => void
  const pending = new Promise<Response>((resolve) => { finish = resolve })
  vi.stubGlobal('fetch', async (request: Request) => {
    if (request.method === 'POST') {
      writes.push(await request.json())
      return pending
    }
    if (new URL(request.url).pathname.endsWith('/summary'))
      return Response.json({ kinds: [{ kind, actions: ['reject', kind === 'wiki_submit' ? 'approve' : 'hide'], quick_approve: module === 'community' ? 'reject' : '' }] })
    if (new URL(request.url).pathname.endsWith('/tasks/task')) return Response.json({ ...task, preview: { title: 'Wiki article' } })
    return Response.json({ items: [task] })
  })
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    return () =>
      h(QuickModerationDrawer, {
        module, onClose: close,
        target: { id: 'post', school: 'east', state: 'published', revision: 1 },
        rights: { decide: true, direct: false, reveal: undefined },
      })
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    messages,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  try {
    rt.client.setQueryData(['my-posts'], {})
    rt.client.setQueryData([module + '-detail'], {})
    await vi.waitFor(() => expect(host.textContent).toContain('T1'))
    host.querySelector<HTMLButtonElement>('button[aria-pressed]')!.click()
    await vi.waitFor(() => expect(host.querySelector('select')).toBeTruthy())
    const reason = host.querySelector('textarea')!
    reason.value = 'Reviewed'
    reason.dispatchEvent(new Event('input'))
    const submit = host.querySelector<HTMLButtonElement>('button[type=submit]')!
    const action = host.querySelector('select')!
    if (kind !== 'wiki_submit') {
      action.value = 'hide'
      action.dispatchEvent(new Event('change'))
      await nextTick()
      expect(submit.disabled).toBe(true)
      expect(host.querySelector('select[required]')).toBeTruthy()
    }
    action.value = 'reject'
    action.dispatchEvent(new Event('change'))
    await nextTick()
    expect(host.querySelector('select[required]')).toBeNull()
    expect(submit.disabled).toBe(false)
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(writes).toHaveLength(1))
    host.querySelector('aside')!.dispatchEvent(new Event('close'))
    await nextTick()
    expect(close).not.toHaveBeenCalled()
    finish(Response.json({}))
    await vi.waitFor(() => expect(close).toHaveBeenCalledOnce())
    await vi.waitFor(() =>
      expect(rt.client.getQueryState([module + '-detail'])?.isInvalidated).toBe(true),
    )
    if (module === 'community') expect(rt.client.getQueryState(['my-posts'])?.isInvalidated).toBe(true)
    expect(writes).toEqual([{ action: 'reject', expected_revision: 1, reason: 'Reviewed' }])
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it('keeps the Wiki section and campus on both queue requests and the triage link', async () => {
  const urls: URL[] = []
  const section = '00000000-1111-2222-3333-444444444444'
  vi.stubGlobal('fetch', async (request: Request) => {
    urls.push(new URL(request.url))
    return Response.json({ items: [], kinds: [] })
  })
  const root = defineComponent(() => () =>
    h(QuickModerationDrawer, {
      module: 'wiki',
      target: { id: 'page', school: 'east', campus: 'north', section_id: section, short_code: '1234567890', state: 'published', revision: 1 },
      rights: { decide: true, direct: true, reveal: undefined },
    }),
  )
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'wiki.title' } }], messages, {})
  const host = document.createElement('div')
  app.mount(host)
  try {
    await vi.waitFor(() => expect(urls).toHaveLength(2))
    expect(host.querySelector('a[href="/admin/wiki?school=east&code=1234567890"]')).toBeTruthy()
    const link = host.querySelector('a[href^="/admin/moderation/"]')!.getAttribute('href')!
    expect(link).toMatch(/^\/admin\/moderation\/triage\?/)
    expect(urls.map(u => u.pathname.split('/').at(-1)).sort()).toEqual(['summary', 'tasks'])
    for (const url of [...urls, new URL(link, location.origin)]) {
      expect(Object.fromEntries(url.searchParams)).toMatchObject({
        module: 'wiki', school: 'east', campus: 'north', group_id: 'wiki.' + section,
      })
    }
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
