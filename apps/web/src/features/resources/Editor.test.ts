// @vitest-environment jsdom
import { File } from 'node:buffer'
import { webcrypto } from 'node:crypto'
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { RouterView } from 'vue-router'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import Editor from './Editor.vue'

vi.mock('../../shared/ui/AppSelect.vue', () => ({ default: () => null }))
vi.mock('./api', () => ({
  useResourceOptions: () => ({
    school: ref('east'), search: ref(''), error: ref(undefined),
    courses: ref([]),
    directories: ref([]),
    meta: ref({
      categories: [{ id: 'category', names: {} }], upload_enabled: true, max_files: 5, max_bytes: 10000,
      upload_license: { slug: 'upload-license', version: 'v1', digest: 'a'.repeat(64) },
    }),
  }),
}))

let stop: (() => void) | undefined
afterEach(() => {
  stop?.()
  stop = undefined
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
  localStorage.clear()
  history.replaceState({}, '', '/')
})
async function editor(create = false, failure: number | 'network' = 503) {
  const host = document.createElement('div')
  const writes: {
    method: string
    path: string
    key: string | null
    body: Record<string, unknown>
  }[] = []
  const deletes: string[] = []
  let uploadSignal: AbortSignal | undefined
  let revision = 3
  let rt!: ReturnType<typeof useRuntime>
  const root = defineComponent(() => {
    rt = useRuntime()
    return () => h(RouterView)
  })
  const getTitle = () => host.querySelector<HTMLInputElement>('[name=resource-title]')
  const transport = vi.fn(async (r: Request) => {
    const { pathname, searchParams } = new URL(r.url)
    if (pathname.endsWith('/me/resources')) {
      const code = searchParams.get('short_code')
      return Response.json({
        items: [
          {
            id: 'id-' + code,
            short_code: code,
            revision, state: 'draft',
            course_id: 'course',
            version: {
              state: 'draft', title: 'title-' + code,
              origin_kind: 'original',
              access: 'restricted',
              category_id: 'category',
              files: [{ media_asset_id: 'a', display_name: 'file' }],
            },
          },
        ],
      })
    }
    if (r.method === 'DELETE') {
      deletes.push(pathname)
      return Response.json({})
    }
    if (r.method === 'PATCH') {
      uploadSignal = r.signal
      return new Promise<Response>((_, reject) =>
        r.signal.addEventListener('abort', () => reject(r.signal.reason)),
      )
    }
    if (pathname.endsWith('/uploads'))
      return Response.json(
        create
          ? { id: 'done', asset_id: 'asset', sha256: 'abc' }
          : { id: 'incomplete', uploaded_bytes: 0 },
      )
    if (r.method !== 'GET') {
      writes.push({
        key: r.headers.get('Idempotency-Key'),
        method: r.method,
        path: pathname,
        body: await r.json(),
      })
      if (pathname.endsWith('/submit') && writes.length === 2) {
        if (failure === 'network') throw new TypeError('lost receipt')
        return new Response(null, { status: failure })
      }
      return Response.json({ id: 'id-123', revision: ++revision })
    }
    return Response.json([])
  })
  vi.stubGlobal('crypto', webcrypto)
  vi.stubGlobal('fetch', transport)
  history.replaceState({}, '', create ? '/resources/new' : '/resources/123/edit')
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const app = createShell(
    root,
    [
      { path: '/resources/new', component: Editor, meta: { title: 'resources.new' } },
      { path: '/resources/:code/edit', component: Editor, meta: { title: 'resources.edit' } },
      {
        path: '/me/resources',
        component: defineComponent(() => () => h('p', 'done')),
        meta: { title: 'resources.mine' },
      },
    ],
    messages,
    {},
  )
  app.mount(host)
  rt.http.bindSession(rt.csrf())
  stop = () => app.unmount()
  await rt.router.isReady()
  await vi.waitFor(() => expect(getTitle()?.value).toBe(create ? '' : 'title-123'))
  async function acceptLicense() {
    const checkbox = host.querySelector<HTMLInputElement>('[name=upload-license]')!
    checkbox.checked = true
    checkbox.dispatchEvent(new Event('change'))
    await nextTick()
  }
  async function next(accept = true) {
    host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await nextTick()
    if (accept) await acceptLicense()
  }
  const submit = () => host.querySelector<HTMLButtonElement>('section .btn-primary')!
  async function upload() {
    await next()
    const input = host.querySelector('input[type=file]')!
    const file = new File(['abc'], 'demo.txt')
    Object.defineProperty(input, 'files', { value: [file] })
    input.dispatchEvent(new Event('change'))
  }
  return {
    host,
    getTitle,
    acceptLicense,
    next,
    submit,
    writes,
    rt,
    upload,
    deletes,
    signal: () => uploadSignal,
    advance: () => revision++,
  }
}

it('requires confirmation of the displayed license before saving an original edit', async () => {
  const { host, next, acceptLicense, submit, writes } = await editor()
  await next(false)
  expect(host.querySelector('a[target=_blank]')?.getAttribute('href')).toBe('/legal/upload-license/versions/v1')
  expect(submit().disabled).toBe(true)
  submit().click()
  expect(writes).toHaveLength(0)
  await acceptLicense()
  submit().click()
  await vi.waitFor(() => expect(writes).toHaveLength(2))
  expect(writes[0].body).toMatchObject({
    origin_kind: 'original', access: 'restricted', upload_license_version: 'v1', upload_license_digest: 'a'.repeat(64),
  })
})

it.each([503, 'network'] as const)(
  'replays only submit after a lost %s receipt despite a locale refresh',
  async (failure) => {
    const { host, rt, getTitle, next, submit, writes, advance } = await editor(false, failure)
    const title = getTitle()!
    title.value = 'local changes'
    title.dispatchEvent(new Event('input'))
    advance()
    rt.locale.value = 'fr-FR'
    await vi.waitFor(() => expect(rt.scope().locale).toBe('fr-FR'))
    await vi.waitFor(() => expect(getTitle()?.value).toBe('local changes'))
    await next()
    submit().click()
    await vi.waitFor(() => expect(host.querySelector('[role=alert]')).toBeTruthy())
    expect(writes[0]).toMatchObject({
      method: 'PUT',
      path: '/api/v1/resources/id-123',
      body: { expected_revision: 3, title: 'local changes' },
    })
    expect(writes[1]).toMatchObject({
      method: 'POST',
      path: '/api/v1/resources/id-123/submit',
      body: { expected_revision: 5 },
    })
    expect(submit().disabled).toBe(true)
    expect(host.querySelector<HTMLInputElement>('input[type=file]')!.disabled).toBe(true)
    expect(writes[1].key).toBeTruthy()
    expect(writes[1].key).not.toBe(writes[0].key)
    host.querySelector<HTMLButtonElement>('[role=alert] button')!.click()
    await vi.waitFor(() => expect(host.textContent).toBe('done'))
    expect(writes).toHaveLength(3)
    expect(writes[2]).toEqual(writes[1])
  },
)
it('does not recreate a new resource or delete a completed upload after submit fails', async () => {
  const { host, upload, submit, writes, deletes } = await editor(true, 422)
  await upload()
  await vi.waitFor(() => expect(submit().disabled).toBe(false))
  submit().click()
  await vi.waitFor(() => expect(host.querySelector('[role=alert]')).toBeTruthy())
  submit().click()
  await vi.waitFor(() => expect(writes).toHaveLength(4))
  expect(writes[0]).toMatchObject({ method: 'POST', path: '/api/v1/schools/east/resources' })
  expect(writes[2]).toMatchObject({
    method: 'PUT',
    path: '/api/v1/resources/id-123',
    body: { expected_revision: 4 },
  })
  expect(writes[3].body.expected_revision).toBe(5)
  stop?.()
  stop = undefined
  expect(deletes).toEqual([])
})
it('resets the form when the route reuses the editor for another resource', async () => {
  const { getTitle, rt, next } = await editor()
  await next()
  await rt.router.push('/resources/456/edit')
  await vi.waitFor(() => expect(getTitle()?.value).toBe('title-456'))
})
it.each(['cancel', 'unmount', 'logout'])(
  'cleans incomplete upload on %s only within the original session',
  async (action) => {
    const { host, rt, upload, deletes, signal } = await editor()
    await upload()
    await vi.waitFor(() => expect(signal()).toBeDefined())
    if (action === 'cancel') host.querySelector<HTMLButtonElement>('progress + button')!.click()
    if (action === 'unmount') {
      stop?.()
      stop = undefined
    }
    if (action === 'logout') rt.clearSession(false)
    await nextTick()
    expect(signal()?.aborted).toBe(true)
    expect(deletes).toEqual(action === 'logout' ? [] : ['/api/v1/media/uploads/incomplete'])
  },
)

it('F05-002 F05-004 F05-007 clears the input, allows a re-pick and focuses each new step or error', async () => {
  const before = HTMLElement.prototype.scrollIntoView
  const scroll = vi.fn()
  HTMLElement.prototype.scrollIntoView = scroll
  try {
    const { host, next, submit } = await editor(true)
    await next()
    expect(scroll).toHaveBeenCalled()
    const input = host.querySelector<HTMLInputElement>('input[type=file]')!
    const set = vi.fn()
    Object.defineProperty(input, 'value', { configurable: true, set })
    Object.defineProperty(input, 'files', { value: [new File(['abc'], 'repeat.txt')] })
    const pick = () => input.dispatchEvent(new Event('change'))
    pick()
    expect(set).toHaveBeenCalledWith('')
    await vi.waitFor(() => expect(host.querySelector('.file')?.textContent).toContain('repeat.txt'))
    await vi.waitFor(() => expect(submit().disabled).toBe(false))
    pick()
    await vi.waitFor(() => expect(host.querySelector('[role=alert]')).toBeTruthy())
    expect(host.querySelectorAll('.file')).toHaveLength(1)
    host.querySelector<HTMLButtonElement>('.file button')!.click()
    await nextTick()
    expect(host.querySelectorAll('.file')).toHaveLength(0)
    pick()
    await vi.waitFor(() => expect(host.querySelectorAll('.file')).toHaveLength(1))
    expect(set).toHaveBeenCalledTimes(3)
    await vi.waitFor(() => expect(submit().disabled).toBe(false))
    scroll.mockClear()
    submit().click()
    await vi.waitFor(() => expect(host.querySelector('[role=alert]')?.getAttribute('tabindex')).toBe('-1'))
    expect(scroll).toHaveBeenCalled()
  } finally { HTMLElement.prototype.scrollIntoView = before }
})
