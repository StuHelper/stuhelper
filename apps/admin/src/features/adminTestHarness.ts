import { defineComponent, h, type Component } from 'vue'
import { RouterView } from 'vue-router'
import { afterEach, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import { directModeration } from './moderation/api'
import { reviewModeration } from './academic/reviewModeration'
vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  const dialog = defineComponent({
    inheritAttrs: false,
    props: ['open', 'title', 'okButtonProps', 'confirmLoading', 'footer'],
    emits: ['ok', 'cancel', 'close', 'update:open'],
    setup(props, { slots, emit, attrs }) {
      return () =>
        !props.open
          ? null
          : h('aside', { 'data-testid': attrs['data-testid'] }, [
              slots.default?.(),
              h('button', {
                class: 'ok',
                disabled: props.confirmLoading || props.okButtonProps?.disabled,
                onClick: () => emit('ok'),
              }),
              h('button', {
                class: 'close',
                onClick() {
                  emit('cancel')
                  emit('close')
                },
              }),
            ])
    },
  })
  return {
    ...ui,
    Drawer: dialog,
    Modal: dialog,
    Select: defineComponent({
      props: ['value', 'options', 'mode', 'disabled'],
      emits: ['change', 'update:value', 'search'],
      setup(props, { emit }) {
        return () =>
          h(
            'select',
            {
              multiple: !!props.mode,
              disabled: props.disabled,
              value: props.value,
              onChange: (e: Event) => {
                const target = e.target as HTMLSelectElement
                const values = Array.from(target.selectedOptions, (o) => o.value)
                const value = props.mode ? values : values[0]
                emit('update:value', value)
                emit('change', value)
              },
            },
            props.options?.map((o: { value: string; label: string }) =>
              h('option', { value: o.value }, o.label),
            ),
          )
      },
    }),
  }
})

export const t = (key: string) => (admin['zh-CN'] as Record<string, string>)[key]
export const conflict = () => Response.json({ code: 'conflict' }, { status: 409 })
export const button = (host: Element, key: string) =>
  [...host.querySelectorAll('button')].find(
    (b) => b.textContent?.replace(/\s/g, '') === t(key).replace(/\s/g, ''),
  )!
export const field = (host: Element, selector: string) =>
  host.querySelector<HTMLInputElement>(selector)!
export const testId = (host: Element, id: string) => field(host, '[data-testid="' + id + '"]')
export function set(el: HTMLInputElement, value: string) {
  el.value = value
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
}
let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  history.replaceState({}, '', '/')
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
})
export async function mount(
  view: Component,
  handler: (url: URL, req: Request) => Response | Promise<Response>,
  { path = '/?school=east', superAdmin = true, width = 0 } = {},
) {
  history.replaceState({}, '', path)
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('matchMedia', () => ({
    matches: false,
    addListener() {},
    removeListener() {},
    addEventListener() {},
    removeEventListener() {},
  }))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private cb: (value: unknown[]) => void) {}
      observe(target: Element) {
        if (width && target.classList.contains('gap-3'))
          this.cb([{ target, contentRect: { width, height: 800 } }])
      }
      unobserve() {}
      disconnect() {}
    },
  )
  const principal = {
    id: 'admin',
    username: 'admin',
    display_name: 'Admin',
    is_super_admin: superAdmin,
    consent_required: false,
    closure_effective_at: null,
    permissions: [],
    grants: [],
  }
  vi.stubGlobal('fetch', (req: Request) => {
    const url = new URL(req.url)
    if (url.pathname.endsWith('/auth/session')) return Response.json(principal)
    return handler(url, req)
  })
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(principal, rt.csrf())
    return () => h(RouterView)
  })
  const app = createShell(
    root,
    [
      { path: '/', component: view, meta: { title: 'common.home' } },
      {
        path: '/schools',
        component: defineComponent(() => () => null),
        meta: { title: 'catalog.schools' },
      },
    ],
    admin,
    {},
  )
  app.provide(directModeration, reviewModeration)
  const host = document.createElement('div')
  document.body.append(host)
  app.mount(host)
  stop = () => {
    app.unmount()
    host.remove()
  }
  await rt.router.isReady()
  return { host, rt }
}
