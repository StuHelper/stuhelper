// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import TriageCard from './TriageCard.vue'

vi.mock('./DecisionSummary.vue', () => ({
  default: defineComponent(() => () => h('p', 'Task preview')),
}))
vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Drawer: defineComponent({
      props: { open: Boolean },
      setup(props, { slots }) {
        return () => (props.open ? h('aside', slots.default?.()) : null)
      },
    }),
  }
})

function mountCard(kind: string, quick_approve: string, quick_reject: string) {
  const move = vi.fn()
  const send = vi.fn(async () =>
    Response.json(
      { id: 'item', revision: 1, ticket_no: 'T1', state: 'waiting', preview: {} },
      { headers: { 'Cache-Control': 'no-store' } },
    ),
  )
  vi.stubGlobal('fetch', send)
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(
      {
        id: 'a',
        username: 'moderator',
        display_name: 'Test',
        consent_required: false,
        closure_effective_at: null,
        is_super_admin: false,
        permissions: [],
        grants: [],
      },
      rt.csrf(),
    )
    return () =>
      h(TriageCard, {
        id: 'item',
        first: false,
        only: false,
        onMove: move,
        spec: {
          kind,
          module: 'sample',
          actions: ['approve', 'reject', 'hide'],
          batch_actions: [],
          quick_approve,
          quick_reject,
          quick_hide: 'hide',
          proposal_mode: 'none',
        },
      })
  })
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    admin,
    {},
  )
  const host = document.createElement('div')
  app.mount(host)
  return { app, host, move, send }
}

it('only skips on intentional horizontal swipes and always confirms before a decision', async () => {
  const { app, host, move, send } = mountCard('sample', 'approve', 'reject')
  try {
    await vi.waitFor(() => expect(host.querySelector('article')).toBeTruthy())
    function swipe(x: number, y: number, end = 'touchend') {
      for (const [name, clientX, clientY] of [
        ['touchstart', 0, 0],
        ['touchmove', x, y],
        [end, x, y],
      ] as const)
        host
          .querySelector('article')!
          .dispatchEvent(Object.assign(new Event(name), { touches: [{ clientX, clientY }] }))
    }
    swipe(-71, 0)
    swipe(-90, 50)
    swipe(-120, 0, 'touchcancel')
    expect(move).not.toHaveBeenCalled()
    swipe(-72, 0)
    expect(move).toHaveBeenCalledExactlyOnceWith(1)
    swipe(90, 12)
    await nextTick()
    const form = host.querySelector('form')!
    expect(form.querySelector<HTMLButtonElement>('[type=submit]')!.disabled).toBe(true)
    form.dispatchEvent(new Event('submit', { cancelable: true }))
    expect(send).toHaveBeenCalledTimes(1)
    const input = form.querySelector<HTMLInputElement>('[name=reason]')!
    input.value = 'Reviewed'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(form.querySelector<HTMLButtonElement>('[type=submit]')!.disabled).toBe(false)
    expect(send).toHaveBeenCalledTimes(1)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

it.each([
  { action: 'reject', button: '.ant-btn-primary', required: false },
  { action: 'hide', button: '.ant-btn-dangerous', required: true },
])('checks the category requirement for $action on reports', async ({ action, button, required }) => {
  const { app, host } = mountCard('sample_report', 'reject', 'hide')
  try {
    await vi.waitFor(() => expect(host.querySelector('article')).toBeTruthy())
    host.querySelector<HTMLButtonElement>('footer ' + button)!.click()
    await nextTick()
    const form = host.querySelector('form')!
    expect(form.textContent).toContain(admin['zh-CN']['page.moderation.actions.' + action])
    const input = form.querySelector<HTMLInputElement>('[name=reason]')!
    input.value = 'Reviewed'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(form.querySelector<HTMLButtonElement>('[type=submit]')!.disabled).toBe(required)
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})
