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
      props: { open: Boolean, closable: Boolean, maskClosable: Boolean, keyboard: Boolean },
      emits: ['close'],
      setup(props, { slots, emit }) {
        return () => props.open ? h('aside', {
          'data-locked': !props.closable && !props.maskClosable && !props.keyboard,
          onClick: () => emit('close'),
        }, slots.default?.()) : null
      },
    }),
  }
})

function mountCard(kind: string, quick_approve: string, quick_reject: string, actions = ['approve', 'reject', 'hide']) {
  const move = vi.fn()
  const module = kind.split('_')[0]
  document.cookie = 'stuhelper_csrf=test; Path=/'
  let rt!: ReturnType<typeof useRuntime>
  const send = vi.fn(async () =>
    Response.json(
      { id: 'item', module, content_kind: kind, revision: 1, ticket_no: 'T1', state: 'waiting', preview: {} },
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
    rt = useRuntime()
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
          module,
          actions,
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
  app.onUnmount(() => { document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/' })
  return { app, host, move, send, rt }
}

it('only skips on intentional horizontal swipes and always confirms before a decision', async () => {
  const { app, host, move, send, rt } = mountCard('sample', 'approve', 'reject')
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
    let finish!: (response: Response) => void
    send.mockReturnValueOnce(new Promise((resolve) => { finish = resolve }))
    rt.client.setQueryData(['admin-moderation'], {})
    form.dispatchEvent(new Event('submit', { cancelable: true }))
    await vi.waitFor(() => expect(send).toHaveBeenCalledTimes(2))
    const drawer = host.querySelector('aside')!
    expect(drawer.dataset.locked).toBe('true')
    drawer.click()
    await nextTick()
    expect(host.querySelector('form')).toBe(form)
    finish(Response.json({}))
    await vi.waitFor(() => expect(rt.client.getQueryState(['admin-moderation'])?.isInvalidated).toBe(true))
    expect(host.querySelector('form')).toBeNull()
  } finally {
    app.unmount()
    vi.unstubAllGlobals()
  }
})

const swipeCases = {
  wiki_report: { quick_approve: '', actions: ['reject', 'hide'], expected: '' },
  wiki_submit: { quick_approve: '', actions: ['approve', 'reject'], expected: 'approve' },
  community_post_report: { quick_approve: 'reject', actions: ['approve', 'reject', 'hide'], expected: 'reject' },
}
it.each(Object.entries(swipeCases))('respects the right-swipe decision configured for %s', async (kind, spec) => {
  const { app, host, send } = mountCard(kind, spec.quick_approve, 'hide', spec.actions)
  try {
    await vi.waitFor(() => expect(host.querySelector('article')).toBeTruthy())
    const card = host.querySelector('article')!
    for (const [name, clientX] of [['touchstart', 0], ['touchmove', 100], ['touchend', 100]] as const)
      card.dispatchEvent(Object.assign(new Event(name), { touches: [{ clientX, clientY: 0 }] }))
    await nextTick()
    if (spec.expected) {
      expect(host.querySelector('aside .ant-select-selection-item')?.textContent)
        .toBe(admin['zh-CN']['page.moderation.actions.' + spec.expected])
    } else expect(host.querySelector('aside')).toBeNull()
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
