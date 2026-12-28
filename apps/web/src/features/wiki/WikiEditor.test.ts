// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { createShell, useRuntime } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { hasLeaveWarning } from '../../shared/composables/leave'
import WikiEditor from './WikiEditor.vue'
import WikiCodeMirror from './WikiCodeMirror.vue'
import WikiMarkdown from './WikiMarkdown.vue'

const school = 'east'
const code = '1234567890'
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  vi.unstubAllGlobals()
  document.cookie = 'stuhelper_csrf=; Max-Age=0; Path=/'
})
function mount(render: () => ReturnType<typeof h>, closure: string | null = null) {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  document.cookie = 'stuhelper_csrf=test; Path=/'
  const root = defineComponent(() => {
    const rt = useRuntime()
    rt.confirmSession(
      {
        id: 'actor',
        display_name: '',
        username: 'editor',
        is_super_admin: false,
        permissions: [],
        grants: [],
        closure_effective_at: closure,
        consent_required: false,
      },
      rt.csrf(),
    )
    return render
  })
  const app = createShell(
    root,
    [{ path: '/:pathMatch(.*)*', component: root, meta: { title: 'wiki.edit' } }],
    messages,
    {},
  )
  unmount = () => app.unmount()
  const host = document.createElement('div')
  app.mount(host)
  return host
}

it('keeps cleanup available without edit-context during account closure, even after withdrawal', async () => {
  const paths: string[] = []
  let withdrawn = false
  let firstFetch = true
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    paths.push(path)
    if (path.endsWith('/workspace') && firstFetch) {
      firstFetch = false
      return Response.json({ code: 'invalid' }, { status: 422 })
    }
    if (path.endsWith('/workspace'))
      return Response.json({
        edit_mode: 'review_required',
        items: [
          { short_code: code, draft_id: 'draft', draft_revision: 3, title: 'Private note', updated_at: '2026-01-01T00:00:00Z' },
          { short_code: code, submission_id: 'proposal', title: 'Proposal', updated_at: '2026-01-01T00:00:00Z' },
        ],
      })
    if (path.endsWith('/withdraw')) {
      withdrawn = true
      return Response.json({})
    }
    if (path.endsWith('/submissions/proposal'))
      return Response.json({
        id: 'proposal',
        state: withdrawn ? 'failed' : 'waiting',
        decision_action: withdrawn ? 'withdrawn' : '',
      })
    if (path.endsWith('/tree')) return Response.json({ sections: [], pages: [] })
    return Response.json([])
  })
  const host = mount(() => h(WikiEditor, { school, code }), '2099-01-01T00:00:00Z')
  await vi.waitFor(() => expect(host.querySelector('[role=alert] button')).toBeTruthy())
  expect(paths.some((path) => path.endsWith('/edit-context'))).toBe(false)
  expect(host.querySelector('[role=alert] button')?.textContent).toContain(messages.initial['zh-CN']['common.retry'])
  host.querySelector<HTMLButtonElement>('[role=alert] button')!.click()
  const withdraw = () => host.querySelector<HTMLButtonElement>('[data-testid=wiki-proposal] button')
  await vi.waitFor(() => expect(withdraw()).toBeTruthy())
  expect(paths.some((path) => path.endsWith('/edit-context'))).toBe(false)
  expect(host.querySelector('textarea')).toBeNull()
  withdraw()!.click()
  await vi.waitFor(() => expect(host.textContent).toContain(messages.initial['zh-CN']['wiki.withdrawn']))
  expect(paths.some((path) => path.endsWith('/edit-context'))).toBe(false)
  expect(host.querySelector<HTMLButtonElement>('.btn-danger')?.disabled).toBe(false)
})

it('revokes the previous local URL when the same asset ID is uploaded twice', async () => {
  const revoke = vi.fn()
  const create = vi.fn().mockReturnValueOnce('blob:first').mockReturnValueOnce('blob:second')
  vi.stubGlobal(
    'URL',
    class extends URL {
      static createObjectURL = create
      static revokeObjectURL = revoke
    },
  )
  vi.stubGlobal('fetch', async () => Response.json({ asset_id: 'same-asset' }))
  const host = mount(() => h(WikiMarkdown, { school, code, busy: false, uploading: false, modelValue: '' }))
  const input = host.querySelector<HTMLInputElement>('input[type=file]')!
  Object.defineProperty(input, 'files', { value: [new File(['image'], 'pic.png', { type: 'image/png' })] })
  for (const count of [1, 2]) {
    input.dispatchEvent(new Event('change'))
    await vi.waitFor(() => expect(create).toHaveBeenCalledTimes(count))
  }
  expect(revoke).toHaveBeenCalledExactlyOnceWith('blob:first')
  unmount!()
  unmount = undefined
  expect(revoke.mock.calls).toEqual([['blob:first'], ['blob:second']])
})

it('keeps CodeMirror edits and externally loaded drafts in sync', async () => {
  const editor = ref<{ insert: (start: string, end: string) => void }>()
  const value = ref('abc')
  const host = mount(() =>
    h(WikiCodeMirror, {
      school,
      ref: editor,
      modelValue: value.value,
      'onUpdate:modelValue': (next: string) => {
        value.value = next
      },
    }),
  )
  editor.value!.insert('**', '**')
  expect(value.value).toBe('****abc')
  value.value = 'updated draft'
  await nextTick()
  expect(host.querySelector('.cm-content')?.textContent).toBe('updated draft')
})

it('drops the unsaved warning when a 403 clears the editor', async () => {
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    if (path.endsWith('/edit-context'))
      return Response.json({
        edit_mode: 'review_required',
        can_edit: true,
        can_submit_review: true,
        page_revision: 1,
        markdown: 'Original',
        revision: { title: 'Title', id: 'base' },
      })
    if (path.endsWith('/submissions')) return Response.json({ code: 'forbidden' }, { status: 403 })
    if (path.endsWith('/workspace')) return Response.json({ items: [] })
    if (path.endsWith('/tree')) return Response.json({ sections: [], pages: [] })
    if (path.endsWith('/preview')) return Response.json({ images: [], resolved_links: [], nodes: [], toc: [] })
    return Response.json([])
  })
  const host = mount(() => h(WikiEditor, { school, code }))
  await vi.waitFor(() => expect(host.querySelector('textarea')).toBeTruthy())
  const summary = host.querySelector<HTMLInputElement>('[name=summary]')!
  summary.value = 'unsaved'
  summary.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  expect(hasLeaveWarning()).toBe(true)
  host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await vi.waitFor(() => expect(host.querySelector('form')).toBeNull())
  expect(hasLeaveWarning()).toBe(false)
})

it.each(['wiki_base_changed', 'wiki_page_changed'])(
  'preserves the narrow editor on %s and submits against the fresh base',
  async (code409) => {
    const sent: Record<string, unknown>[] = []
    let version = 1
    vi.stubGlobal('fetch', async (request: Request) => {
      const path = new URL(request.url).pathname
      if (path.endsWith('/edit-context'))
        return Response.json({
          edit_mode: 'review_required',
          can_edit: true,
          can_submit_review: true,
          protection: 'open',
          page_revision: version,
          markdown: 'online ' + version,
          revision: { title: 'Title', id: 'id-' + version },
        })
      if (path.endsWith('/submissions')) {
        sent.push(await request.json())
        version++
        return Response.json({ code: code409 }, { status: 409 })
      }
      if (path.endsWith('/preview'))
        return Response.json({ images: [], resolved_links: [], nodes: [], toc: [] })
      if (path.endsWith('/workspace')) return Response.json({ items: [] })
      if (path.endsWith('/tree')) return Response.json({ sections: [], pages: [] })
      return Response.json([])
    })
    const host = mount(() => h(WikiEditor, { school, code }))
    await vi.waitFor(() => expect(host.querySelector('textarea')).toBeTruthy())
    const text = host.querySelector('textarea')!
    const summary = host.querySelector<HTMLInputElement>('[name=summary]')!
    text.value = 'my local copy'
    summary.value = 'edit'
    for (const input of [text, summary]) input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    const submit = () => host.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    submit()
    await vi.waitFor(() => expect(host.querySelector('.text-diff')?.textContent).toContain('online 2'))
    expect(text.value).toBe('my local copy')
    text.value = 'manual merge'
    text.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    submit()
    await vi.waitFor(() =>
      expect(sent[1]).toMatchObject({
        base_revision_id: 'id-2',
        expected_page_revision: 2,
        markdown: 'manual merge',
        request_review: true,
      }),
    )
  },
)
