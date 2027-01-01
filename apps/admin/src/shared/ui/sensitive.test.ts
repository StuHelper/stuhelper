// @vitest-environment jsdom
import { defineComponent, h, nextTick, ref } from 'vue'
import { expect, it, vi } from 'vitest'
import { deferred } from '../../../../../packages/test-utils/deferred'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import admin from '@stuhelper/i18n/admin'
import ResourceDrawer from '../../features/resources/ResourceDrawer.vue'
import AuthorReveal from './AuthorReveal.vue'
import AttachmentPreviewModal from './AttachmentPreviewModal.vue'
import CatalogEditForm from '../../features/academic/CatalogEditForm.vue'
import CatalogLifecyclePanel from '../../features/academic/CatalogLifecyclePanel.vue'
import type { Schema } from '../../features/academic/api'
import StructureModal from '../../features/academic/StructureModal.vue'

// Use the real Alert, inputs and form actions. Portal transitions need a browser.
vi.mock('ant-design-vue', async (original) => {
  const ui = await original<typeof import('ant-design-vue')>()
  return {
    ...ui,
    Popconfirm: defineComponent({
      inheritAttrs: false,
      emits: ['confirm'],
      setup(_, { emit }) {
        return () => h('button', { class: 'confirm', onClick: () => emit('confirm') }, 'Confirm')
      },
    }),
    Drawer: defineComponent({
      inheritAttrs: false,
      setup(_, { slots, attrs }) {
        return () => h('aside', [String(attrs.title), slots.default?.()])
      },
    }),
    Modal: defineComponent({
      inheritAttrs: false,
      setup(_, { slots, attrs }) {
        return () => h('section', { onCancel: attrs.onCancel }, slots.default?.())
      },
    }),
  }
})

vi.mock('../../features/academic/CatalogObjectSelect.vue', () => ({
  default: defineComponent({
    inheritAttrs: false,
    emits: ['select'],
    setup(_, { emit }) {
      return () =>
        h(
          'button',
          {
            type: 'button',
            class: 'target',
            onClick: () => emit('select', { ...teacher, id: 'other' }),
          },
          'Other',
        )
    },
  }),
}))
const base = {
  id: 'source',
  name: 'Demo',
  revision: 1,
  status: 'active',
  created_at: '',
  updated_at: '',
}
const structure: Schema['Structure'] = {
  my_schedule_enabled: false,
  ...base,
  slug: 'east',
  code: 'E',
  campuses: [],
  categories: [],
  departments: [],
  natures: [],
  description: '',
  english_name: '',
  short_name: '',
}
const teacher: Schema['TeacherItem'] = {
  ...base,
  aliases: [],
  avatar_url: '',
  bio: '',
  campus_id: null,
  canonical_id: null,
  course_count: 0,
  department_id: null,
  homepage_url: '',
  recommendation: 'unrated',
  review_count: 0,
  short_code: '1234567890',
  title: '',
}
const user = {
  id: 'tester',
  username: 'tester',
  display_name: 'Tester',
  is_super_admin: true,
  grants: [],
  permissions: [],
  consent_required: false,
  closure_effective_at: null,
}
const preview = '/api/v1/admin/groups/files/abc/preview'
const reveal = '/api/v1/admin/groups/abc/author-reveal'
function mount(
  render: () => ReturnType<typeof h>,
  transport: (request: Request) => Promise<Response>,
) {
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    rt.confirmSession(user, rt.csrf())
    return render
  })
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const host = document.createElement('div')
  vi.stubGlobal('fetch', transport)
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  const app = createShell(
    root,
    [{ path: '/', component: root, meta: { title: 'common.home' } }],
    admin,
    {},
  )
  app.mount(host)
  return {
    host,
    rt,
    stop: () => {
      app.unmount()
      document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
      vi.unstubAllGlobals()
    },
  }
}
function submit(host: HTMLElement) {
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
}
it.each(['author', 'attachment'])(
  'keeps the %s alert open on scoped 403 and dismisses it on demotion',
  async (kind) => {
    const onClose = vi.fn()
    const { host, rt, stop } = mount(
      () =>
        kind === 'author'
          ? h(AuthorReveal, { path: reveal, onClose })
          : h(AttachmentPreviewModal, { url: preview, name: 'demo', onClose }),
      async (req) =>
        req.url.endsWith('/session') ? Response.json(user) : new Response(null, { status: 403 }),
    )
    try {
      if (kind === 'author') submit(host)
      await vi.waitFor(() =>
        expect(host.querySelector('.ant-alert-error')?.textContent).toContain(
          admin['zh-CN']['error.forbidden'],
        ),
      )
      expect(onClose).not.toHaveBeenCalled()
      rt.confirmSession({ ...user, is_super_admin: false }, rt.csrf())
      expect(onClose).toHaveBeenCalledOnce()
    } finally {
      stop()
    }
  },
)
it.each(['author', 'attachment'])(
  'closes %s on 401 before the response body settles',
  async (kind) => {
    const open = ref(true)
    const onClose = vi.fn(() => {
      open.value = false
    })
    const readBody = vi.fn()
    const { host, stop } = mount(
      () =>
        !open.value
          ? h('div')
          : kind === 'author'
            ? h(AuthorReveal, { path: reveal, onClose })
            : h(AttachmentPreviewModal, { url: preview, name: 'demo', onClose }),
      async () => {
        const response = new Response(null, { status: 401 })
        vi.spyOn(response, 'json').mockImplementation(async () => {
          readBody(onClose.mock.calls.length)
          return null
        })
        return response
      },
    )
    try {
      if (kind === 'author') submit(host)
      await vi.waitFor(() => expect(onClose).toHaveBeenCalledOnce())
      expect(readBody).toHaveBeenCalledWith(1)
      expect(host.querySelector('section')).toBeNull()
    } finally {
      stop()
    }
  },
)
it.each(['structure', 'entry', 'merge'])(
  'rotates the %s idempotency key after editing an uncertain write',
  async (kind) => {
    const keys: string[] = []
    const { host, stop } = mount(
      () => {
        if (kind === 'entry')
          return h(CatalogEditForm, { kind: 'teacher', structure, campuses: [], campus: '*' })
        if (kind === 'merge')
          return h(CatalogLifecyclePanel, { kind: 'teacher', structure, entry: teacher })
        return h(StructureModal, { kind: 'campus', formKey: 1, school: 'east' })
      },
      async (request) => {
        keys.push(request.headers.get('Idempotency-Key')!)
        return new Response('unavailable', { status: 503 })
      },
    )
    function fill(name: string, value: string) {
      const el = host.querySelector<HTMLInputElement>('[name="' + name + '"]')!
      el.value = value
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }
    async function send() {
      const count = keys.length
      await nextTick()
      if (kind === 'merge') host.querySelector<HTMLButtonElement>('.confirm')!.click()
      else submit(host)
      await vi.waitFor(() => expect(keys).toHaveLength(count + 1))
      await vi.waitFor(() => expect(host.querySelector('.ant-alert-error')).toBeTruthy())
    }
    try {
      if (kind === 'structure') fill('slug', 'demo')
      if (kind === 'merge') host.querySelector<HTMLButtonElement>('.target')!.click()
      else fill('name', 'First')
      await send()
      await send()
      expect(keys[0]).toBeTruthy()
      expect(keys[1]).toBe(keys[0])
      fill('reason', 'changed reason')
      await send()
      expect(keys[2]).not.toBe(keys[1])
      if (kind === 'merge') return
      fill('name', 'Second')
      await send()
      expect(keys[3]).not.toBe(keys[2])
    } finally {
      stop()
    }
  },
)

it('emits only one close when attachment revocation and modal cancellation coincide', () => {
  const onClose = vi.fn()
  const { host, rt, stop } = mount(
    () => h(AttachmentPreviewModal, { url: preview, name: 'demo', onClose }),
    async () => new Response('preview'),
  )
  try {
    rt.http.revokeBinaries()
    host.querySelector('section')!.dispatchEvent(new Event('cancel'))
    expect(onClose).toHaveBeenCalledOnce()
  } finally {
    stop()
  }
})

it('invalidates the submitted structure kind even if the modal has switched to another kind', async () => {
  const kind = ref<'term' | 'campus'>('campus')
  const sent = deferred<void>()
  const response = deferred<Response>()
  const { host, rt, stop } = mount(
    () => h(StructureModal, { kind: kind.value, formKey: 1, school: 'east' }),
    () => {
      sent.resolve()
      return response.promise
    },
  )
  const invalidate = vi.spyOn(rt.client, 'invalidateQueries')
  try {
    const name = host.querySelector<HTMLInputElement>('[name=name]')!
    name.value = 'Campus'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    submit(host)
    await sent.promise
    kind.value = 'term'
    await nextTick()
    response.resolve(Response.json({}))
    await vi.waitFor(() => expect(invalidate).toHaveBeenCalled())
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['admin-schools'] })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['admin-structure'] })
    expect(invalidate).not.toHaveBeenCalledWith({ queryKey: ['admin-terms'] })
  } finally {
    stop()
  }
})

it('loads submitted history on demand, retries and moderates the detail revision', async () => {
  const first = deferred<Response>()
  let reads = 0
  let revision = 0
  const { host, stop } = mount(
    () => h(ResourceDrawer, { id: 'item', title: 'List title' }),
    async (request) => {
      if (request.url.endsWith('/admin/resources/item/moderate')) {
        revision = (await request.json()).expected_revision
        return Response.json({})
      }
      if (!request.url.endsWith('/admin/resources/item')) throw new Error(request.url)
      if (++reads === 1) return first.promise
      return Response.json({
        id: 'item',
        revision: 7,
        state: 'published',
        version: { title: 'Fresh title' },
        history: [
          { id: 'one', version_no: 1, title: 'First version', state: 'published', files: [] },
        ],
      })
    },
  )
  try {
    await vi.waitFor(() => expect(reads).toBe(1))
    expect(host.textContent).toContain('List title')
    expect(host.querySelector('.ant-skeleton')).not.toBeNull()
    first.resolve(Response.json({ code: 'not_found' }, { status: 404 }))
    await vi.waitFor(() => expect(host.querySelector('[role="alert"] button')).not.toBeNull())
    host.querySelector<HTMLButtonElement>('[role="alert"] button')!.click()
    await vi.waitFor(() => expect(host.textContent).toContain('First version'))
    expect(host.textContent).toContain('Fresh title')
    host.querySelector<HTMLButtonElement>('aside button')!.click()
    await vi.waitFor(() => expect(revision).toBe(7))
  } finally {
    stop()
  }
})

it.each([
  [403, 'forbidden'],
  [409, 'conflict'],
] as const)(
  'reloads resource details after moderation returns %i without losing the draft',
  async (status, code) => {
    const reload = deferred<Response>()
    let reads = 0
    let writes = 0
    function detail(title: string) {
      return Response.json({
        id: 'item',
        revision: reads,
        state: 'published',
        version: { title },
        history: [
          { id: 'one', version_no: 1, title: 'History entry', state: 'published', files: [] },
        ],
      })
    }
    const { host, stop } = mount(
      () => h(ResourceDrawer, { id: 'item', title: 'List title' }),
      async (request) => {
        if (request.url.endsWith('/session')) return Response.json(user)
        if (request.url.endsWith('/admin/resources/item/moderate')) {
          writes++
          return Response.json({ code }, { status })
        }
        if (request.url.endsWith('/admin/resources/item'))
          return ++reads === 1 ? detail('Initial title') : reload.promise
        throw new Error(request.url)
      },
    )
    const reason = () => host.querySelector<HTMLInputElement>('[name=reason]')!
    try {
      await vi.waitFor(() => expect(host.textContent).toContain('History entry'))
      reason().value = 'Draft reason'
      reason().dispatchEvent(new Event('input', { bubbles: true }))
      await nextTick()
      host.querySelector<HTMLButtonElement>('aside button')!.click()
      await vi.waitFor(() =>
        expect(host.querySelector('.ant-alert-error')?.textContent).toContain(
          admin['zh-CN'][`error.${code}`],
        ),
      )
      expect(host.querySelector('.ant-skeleton')).toBeNull()
      if (status === 403) {
        expect(host.textContent).not.toContain('History entry')
        expect(host.textContent).not.toContain('Initial title')
      }
      expect(reason().value).toBe('Draft reason')
      host.querySelector<HTMLButtonElement>('.ant-alert-error button')!.click()
      await vi.waitFor(() => expect(reads).toBe(2))
      expect(host.querySelector('.ant-skeleton')).not.toBeNull()
      expect(host.querySelector('.ant-alert-error')).toBeNull()
      reload.resolve(detail('Updated title'))
      await vi.waitFor(() => expect(host.textContent).toContain('Updated title'))
      expect(reason().value).toBe('Draft reason')
      expect(writes).toBe(1)
    } finally {
      stop()
    }
  },
)

it('removes a conflict alert on structure reload', async () => {
  const revision = ref(1)
  const { host, stop } = mount(
    () =>
      h(StructureModal, {
        kind: 'campus',
        formKey: revision.value,
        school: 'east',
        row: {
          ...base,
          slug: 'main',
          short_name: 'Main',
          revision: revision.value,
          name: 'v' + revision.value,
        },
        onReload: () => revision.value++,
      }),
    async () => Response.json({ code: 'conflict' }, { status: 409 }),
  )
  try {
    submit(host)
    await vi.waitFor(() => expect(host.querySelector('.ant-alert-error button')).not.toBeNull())
    host.querySelector<HTMLButtonElement>('.ant-alert-error button')!.click()
    await vi.waitFor(() =>
      expect(host.querySelector<HTMLInputElement>('[name=name]')!.value).toBe('v2'),
    )
    expect(host.querySelector('.ant-alert-error')).toBeNull()
  } finally {
    stop()
  }
})

it('reloads mounted resource history after an unrelated preview denial', async () => {
  const session = deferred<Response>()
  let reads = 0
  const { host, rt, stop } = mount(
    () => h(ResourceDrawer, { id: 'item', title: 'List' }),
    async (request) => {
      if (request.url.endsWith('/session')) return session.promise
      if (request.url.endsWith(preview)) return new Response(null, { status: 403 })
      if (!request.url.endsWith('/admin/resources/item')) throw new Error(request.url)
      return Response.json({
        id: 'item',
        revision: ++reads,
        state: 'published',
        version: { title: 'Title' },
        history: [
          {
            id: 'one',
            version_no: reads,
            title: 'History ' + reads,
            state: 'published',
            files: [],
          },
        ],
      })
    },
  )
  try {
    await vi.waitFor(() => expect(host.textContent).toContain('History 1'))
    await expect(rt.http.preview(preview, new AbortController().signal)).rejects.toMatchObject({
      status: 403,
    })
    expect(host.textContent).not.toContain('History 1')
    expect(reads).toBe(1)
    session.resolve(Response.json(user))
    await vi.waitFor(() => expect(host.textContent).toContain('History 2'))
    expect(reads).toBe(2)
  } finally {
    stop()
  }
})
