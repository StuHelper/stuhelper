// @vitest-environment jsdom
import { defineComponent, h, nextTick } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import { deferred } from '../../../../../packages/test-utils/deferred'
import DelegationsView from './DelegationsView.vue'

// Keep the real page, session, mutation and form logic. Chromium exercises the
// Ant portals and keyboard behavior.
vi.mock('ant-design-vue', async (original) => {
  const overlay = defineComponent({
    props: { open: Boolean },
    setup(props, { slots }) {
      return () => props.open ? h('aside', slots.default?.()) : null
    },
  })
  return {
    ...await original<typeof import('ant-design-vue')>(),
    Drawer: overlay,
    Modal: overlay,
    Select: defineComponent({
      props: { mode: String, options: Array<{ value: string; label: string }> },
      emits: ['update:value'],
      setup(props, { emit }) {
        return () => h('div', props.options?.map(({ value, label }) => h('button', {
          type: 'button', onClick: () => emit('update:value', props.mode ? [value] : value),
        }, label)))
      },
    }),
  }
})

const user = {
  id: 'actor', username: 'operator', display_name: 'Operator', is_super_admin: false,
  consent_required: false, closure_effective_at: null, permissions: ['wiki.delegate'],
  grants: [{ permission: 'wiki.delegate', school: 'east', campus: 'main', module: 'wiki', group_id: '*' }],
}
const target = { user_id: 'user', username: 'reader', display_name: 'Reader' }
const template = { template: 'trusted_editor', role_code: 'wiki_trusted_editor', permissions: ['wiki.edit.trusted'] }
const section = { id: 'board', slug: 'guide', names: { 'zh-CN': 'Guide' } }
const scope = {
  template: template.template, role_code: template.role_code, campus: 'main', section_id: section.id,
  section_names: section.names, section_slug: section.slug,
}
const row = { ...target, ...scope, id: 'grant', can_revoke: true }
const plan = { target, already_granted: [], to_create: [scope], existing_bindings: [] }
let stop: () => void
afterEach(() => {
  stop?.()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  vi.unstubAllGlobals()
})

async function mount(preview = async () => Response.json(plan)) {
  document.cookie = 'stuhelper_csrf=test; Path=/'
  vi.stubGlobal('matchMedia', () => ({
    matches: false, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {},
  }))
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const posts: Request[] = []
  let loads = 0
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/auth/session')) return Response.json(user)
    if (path.endsWith('/schools')) return Response.json([{
      slug: 'east', campuses: [{ slug: 'main', name: 'Main' }, { slug: 'south', name: 'South' }],
    }])
    if (request.method === 'GET') {
      loads++
      return Response.json({
        templates: [template], sections: [section],
        bindings: [row, { ...row, id: 'other', can_revoke: false }],
      })
    }
    posts.push(request)
    if (path.endsWith('/preview')) return preview()
    if (path.endsWith('/revoke')) return Response.json({ remaining_bindings: [row, { ...row, id: 'other' }] })
    return Response.json({ created_bindings: [row], bindings: [row] })
  })
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(user, rt.csrf())
    return () => h(DelegationsView)
  })
  const app = createShell(root, [{ path: '/', component: root, meta: { title: 'wiki.delegationsTitle' } }], messages, {})
  const host = document.createElement('div')
  app.mount(host)
  stop = () => app.unmount()
  await rt.router.isReady()
  await rt.router.replace('/?school=east')
  const buttons = (text: string) => [...host.querySelectorAll('button')].filter((b) => b.textContent?.trim() === text)
  const button = (text: string) => buttons(text)[0]
  const submit = () => host.querySelector('aside form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  async function fill(name: string, value: string) {
    const field = host.querySelector<HTMLInputElement>('[name="' + name + '"]')!
    field.value = value
    field.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
  }
  async function inspect() {
    button('新建委派').click()
    await nextTick()
    expect(host.querySelector('aside')?.textContent).toContain('wiki.edit.trusted')
    await fill('username', 'reader')
    host.querySelector<HTMLButtonElement>('[data-testid="grant-sections"] button')!.click()
    await nextTick()
    submit()
    expect(posts).toHaveLength(0)
    button('预览生效范围').click()
    await vi.waitFor(() => expect(posts).toHaveLength(1))
  }
  await vi.waitFor(() => expect(button('新建委派')?.disabled).toBe(false))
  return { rt, host, posts, button, buttons, inspect, fill, submit, loads: () => loads }
}

it('requires preview and a reason, invalidates edited input and submits only the selected campus', async () => {
  const { host, posts, button, inspect, fill, submit, loads } = await mount()
  await inspect()
  expect(host.querySelector('aside')?.textContent).not.toContain('South')
  await vi.waitFor(() => expect(button('确认委派')?.disabled).toBe(true))
  expect(host.textContent).toContain('Reader')
  submit()
  expect(posts).toHaveLength(1)
  await fill('username', 'changed')
  expect(button('确认委派')).toBeUndefined()
  await fill('username', 'reader')
  button('预览生效范围').click()
  await vi.waitFor(() => expect(posts).toHaveLength(2))
  await fill('reason', 'Delegate')
  submit()
  await vi.waitFor(() => expect(posts).toHaveLength(3))
  expect(posts[2].headers.get('Idempotency-Key')).toBeTruthy()
  expect(await posts[2].json()).toEqual({
    username: 'reader', template: 'trusted_editor', section_ids: ['board'], campus: 'main', reason: 'Delegate',
  })
  await vi.waitFor(() => expect(loads()).toBeGreaterThan(1))
})

it('drops late preview data when the school changes', async () => {
  const pending = deferred<Response>()
  const { host, inspect, rt } = await mount(() => pending.promise)
  await inspect()
  await rt.router.replace('/?school=west')
  pending.resolve(Response.json(plan))
  await nextTick()
  expect(host.querySelector('aside')).toBeNull()
  expect(host.querySelector('[data-testid="delegation-preview"]')).toBeNull()
})

it('only revokes an allowed binding and counts distinct remaining sections', async () => {
  const { host, posts, buttons, fill, submit } = await mount()
  const actions = buttons('撤销委派')
  expect(actions).toHaveLength(1)
  actions[0].click()
  await nextTick()
  submit()
  expect(posts).toHaveLength(0)
  await fill('reason', 'Remove')
  submit()
  await vi.waitFor(() => expect(host.textContent).toContain('仍有 1 个板块获授权'))
  expect(posts[0].headers.get('Idempotency-Key')).toBeTruthy()
  expect(await posts[0].json()).toEqual({ binding_id: 'grant', reason: 'Remove' })
})

it('keeps the form and selects the remaining campus when a denial narrows school-wide access', async () => {
  const { host, inspect, loads, rt, posts, button } = await mount(async () =>
    Response.json({ code: 'forbidden' }, { status: 403 }),
  )
  rt.confirmSession({ ...user, grants: [{ ...user.grants[0], campus: '*' }] }, rt.csrf())
  // A wider grant invalidates the session's cached school and template queries.
  await nextTick()
  await vi.waitFor(() => expect(button('新建委派')?.disabled).toBe(false))
  const beforeDenial = loads()
  await inspect()
  expect(await posts[0].json()).not.toHaveProperty('campus')
  await vi.waitFor(() => expect(host.querySelector('aside')?.textContent).toContain('没有访问权限'))
  await vi.waitFor(() => expect(loads()).toBeGreaterThan(beforeDenial))
  expect(host.querySelector<HTMLInputElement>('[name=username]')?.value).toBe('reader')
  expect(host.querySelector('[data-testid="delegation-preview"]')).toBeNull()
  await vi.waitFor(() => expect(button('预览生效范围')?.disabled).toBe(false))
  button('预览生效范围').click()
  await vi.waitFor(() => expect(posts).toHaveLength(2))
  expect(await posts[1].json()).toMatchObject({ campus: 'main' })
})
