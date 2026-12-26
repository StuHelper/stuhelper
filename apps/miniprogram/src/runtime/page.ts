import { HttpError, VIOLATION_CATEGORIES } from '@stuhelper/client-core'
import { ready } from './boot'
import { onClear, session } from './session'
import { observeUI, t, ui } from './i18n'
import { allowed, go, meta, openTarget, type AnyRoute } from './routes'
import {
  miniProgramExtensions,
  resolveExtensionHttpError,
  type MiniProgramErrorAction,
} from './extensions'
import { PreviewFiles, choose } from './files'
import { api, mutation } from './http'

function safeDecode(value: string) {
  try {
    return decodeURIComponent(value)
  } catch {
    return ''
  }
}
type Params = Record<string, string>
type Fields = Record<string, string>
type Data = Record<string, unknown>
type Event = WechatMiniprogram.CustomEvent<{ value: string | boolean | null; checked?: boolean }>
type Handler = (dataset: Params) => void | Promise<unknown>
export type View = ReturnType<typeof view>
export const violations = () =>
  VIOLATION_CATEGORIES.map((value) => ({
    value,
    label: t('violation.categories.' + value + '.name'),
  }))
export const options = (prefix: string, values: readonly string[]) =>
  values.map((value) => ({ value, label: t(prefix + value) }))

function view(
  query: Params,
  render: (data: Data, ready?: () => void) => void,
  select: () => WechatMiniprogram.SelectorQuery,
) {
  const controller = new AbortController()
  const signal = controller.signal
  const files = new PreviewFiles()
  const form: Fields = {}
  const flags: Record<string, boolean> = {}
  const set = (data: Data, ready?: () => void) => {
    signal.throwIfAborted()
    render(data, ready)
  }
  const fill = (fields: Fields = {}, checks: Record<string, boolean> = {}) => {
    Object.assign(form, fields)
    Object.assign(flags, checks)
    set({ form, flags })
  }
  return {
    query,
    form,
    flags,
    set,
    select,
    fill,
    files,
    signal,
    school: query.school || session.school,
    picking: false,
    get viewing() {
      return files.viewing
    },
    async pick(image = false) {
      this.picking = true
      try {
        return await choose(image)
      } finally {
        this.picking = false
      }
    },
    clear() {
      controller.abort()
      files.clear()
      for (const key of Object.keys(form)) delete form[key]
      for (const key of Object.keys(flags)) delete flags[key]
    },
    async preview(path: string, mime: string, size: number, resourceName?: string) {
      signal.throwIfAborted()
      set({ preview: await files.open(path, mime, size, { resourceName }) })
    },
    done(key = 'quick.saved') {
      signal.throwIfAborted()
      wx.showToast({ title: t(key), icon: 'none' })
    },
    back() {
      signal.throwIfAborted()
      if (getCurrentPages().length > 1) wx.navigateBack()
      else go('discover')
    },
  }
}
export function pagination<T>(
  v: View,
  fetch: (cursor?: string) => Promise<{ items: T[] | null; next_cursor?: string }>,
) {
  let items: T[] = []
  let next: string | undefined
  return async (more = false) => {
    const page = await fetch(more ? next : undefined)
    items = [...(more ? items : []), ...(page.items ?? [])]
    next = page.next_cursor
    v.set({ items, more: !!next })
  }
}
export function favorite(kind: 'course' | 'teacher' | 'post' | 'resource' | 'review', id: string) {
  return api().POST('/api/v1/favorites/targets/set', {
    params: mutation(),
    body: { target_kind: kind, target_id: id },
  })
}

interface Handlers {
  load: Handler
  [name: string]: Handler
}
export interface Binding {
  query: Params
  model?: Data
  context?: View
  handlers?: Handlers
  errorAction?: MiniProgramErrorAction
  unsubscribe?: () => void
  unobserve?: () => void
  pending?: () => void
  busy: boolean
  start(): void
  reset(): void
  perform(name: string, data?: Params): Promise<void>
  reading?: boolean
  createSelectorQuery?(): WechatMiniprogram.SelectorQuery
  setData(data: Data, ready?: () => void): void
}
const blank = () => ({
  model: {},
  form: {},
  flags: {},
  error: '',
  errorAction: null as MiniProgramErrorAction | null,
  confirm: '',
  busy: false,
  active: false,
})
// Long articles can exceed the JSCore bridge's per-call limit. Split only large
// arrays/objects, and keep subsequent controls independent of the article body.
function patchModel(page: Binding, patch: Data, ready?: () => void) {
  let batch: Data = {}
  let size = 0
  function add(path: string, value: unknown) {
    const length = (JSON.stringify(value)?.length ?? 0) + path.length + 5
    if (size + length > 192000 && size) {
      page.setData(batch)
      batch = {}
      size = 0
    }
    if (length > 192000 && value && typeof value === 'object') {
      const array = Array.isArray(value)
      page.setData({ [path]: array ? [] : {} })
      for (const [key, child] of Object.entries(value))
        add(array ? path + '[' + key + ']' : path + '.' + key, child)
    } else {
      batch[path] = value
      size += length
    }
  }
  for (const [key, value] of Object.entries(patch)) add('model.' + key, value)
  page.setData(batch, ready)
}

// Native viewers and pickers temporarily obscure the page without navigating away.
export function screen(name: AnyRoute, setup: (v: View) => Handlers, { incremental = false } = {}) {
  const initial = meta(name)
  function detach(page: Binding) {
    page.unsubscribe?.()
    page.unobserve?.()
    page.unsubscribe = undefined
    page.reset()
  }
  return {
    data: { ...blank(), ...ui, heading: initial ? t(initial.title) : '', home: !!initial?.menu },
    onLoad(this: Binding, query: Params) {
      this.query = Object.fromEntries(Object.entries(query).map(([k, v]) => [k, safeDecode(v)]))
    },
    onShow(this: Binding) {
      this.reading = false
      if (this.context?.viewing) this.context.files.clear()
      if (this.unsubscribe) return
      this.unsubscribe = onClear((reason) => {
        if (
          name === 'auth' ||
          miniProgramExtensions().some((ext) =>
            ext.authEntries?.some((entry) => entry.route === name),
          )
        )
          return
        const current = meta(name)
        if (reason === 'background' || reason === 'forbidden') {
          if (current?.root === 'moderation') {
            if (reason === 'background') return detach(this)
            this.reset()
            this.setData({ active: true, error: t('error.forbidden') })
            return
          }
          if (current?.sensitive) {
            if (reason === 'background') {
              if (this.context?.picking) return
              return detach(this)
            }
            this.reset()
            this.setData({ active: true, error: t('error.forbidden') })
            return
          }
          if (name === 'resource' || name === 'post')
            this.context?.set({ preview: null, images: [] })
          else if (name === 'subject')
            this.context?.set({ homepagePhoto: '', homepage: null, revealContacts: false })
          return
        }
        if (reason === 'access' && (name === 'consent' || !session.principal?.consent_required))
          return this.start()
        this.reset()
        if (reason === 'denied') go('auth', {}, true)
      })
      this.unobserve = observeUI(() => this.start())
      this.start()
    },
    onHide(this: Binding) {
      if (this.reading || this.context?.viewing || this.context?.picking) return
      detach(this)
    },
    onUnload(this: Binding) {
      this.query = {}
      detach(this)
    },
    reset(this: Binding) {
      this.reading = false
      this.context?.clear()
      this.context = this.handlers = this.pending = this.model = this.errorAction = undefined
      this.busy = false
      this.setData(blank())
    },
    start(this: Binding) {
      this.reset()
      const model: Data = {}
      this.model = model
      const v = view(
        this.query,
        (patch, ready) => {
          const { form, flags, ...data } = patch
          Object.assign(model, data)
          if (incremental && !form) patchModel(this, data, ready)
          else this.setData(form ? { form, flags } : { model }, ready)
        },
        () => this.createSelectorQuery?.() ?? wx.createSelectorQuery(),
      )
      this.context = v
      void ready.then(() => {
        if (v.signal.aborted) return
        v.school = v.query.school || session.school
        if (session.principal?.consent_required && name !== 'consent' && name !== 'legalReading')
          return go('consent', {}, true)
        if (!allowed(name)) {
          if (!session.principal) go('auth', {}, true)
          else go('me')
          return
        }
        const current = meta(name)
        this.setData({
          ...ui,
          heading: current ? t(current.title) : '',
          home: !!current?.menu,
          active: true,
        })
        this.handlers = setup(v)
        void this.perform('load')
      })
    },
    async perform(this: Binding, action: string, data: Params = {}) {
      const v = this.context
      if (this.busy || !v || !this.handlers || !Object.hasOwn(this.handlers, action)) return
      this.busy = true
      this.errorAction = undefined
      this.setData({ busy: true, error: '', errorAction: null })
      try {
        await this.handlers[action](data)
      } catch (e) {
        const renderError = (error: unknown, active?: boolean) => {
          let rawAction: MiniProgramErrorAction | undefined
          if (error instanceof HttpError) {
            const slug = error.meta?.readingSlug
            if (error.code === 'reading_required' && slug) {
              rawAction = { route: 'legalReading', params: { slug }, label: 'legal.readFull' }
            } else {
              rawAction = resolveExtensionHttpError(error, {
                school: v.school,
                route: name,
                query: v.query,
              })
            }
          }
          const resolved = rawAction
            ? {
                ...rawAction,
                label: t(rawAction.label),
                message: rawAction.message ? t(rawAction.message) : undefined,
              }
            : undefined
          this.errorAction = resolved
          this.setData({
            ...(active ? { active: true } : {}),
            error:
              resolved?.message ||
              t('error.' + (error instanceof HttpError ? error.code : 'internal')),
            errorAction: resolved ?? null,
          })
        }
        if (v.signal.aborted) {
          if (this.unsubscribe && !this.context && e instanceof HttpError && e.status === 403) {
            renderError(e, true)
          }
          return
        }
        if (name === 'editor' && e instanceof HttpError && e.code === 'reading_required') {
          // Keep the review mounted below the reader. Session cleanup still applies.
          this.reading = true
          go('legalReading', { slug: e.meta?.readingSlug || 'review-faq', school: v.school })
          return
        }
        if (e instanceof HttpError && e.status === 409 && this.handlers?.conflict) {
          try {
            await this.handlers.conflict({})
          } catch {
            /* Keep the conflict visible. */
          }
        }
        if (!v.signal.aborted) renderError(e)
      } finally {
        if (this.context === v) {
          this.busy = false
          this.setData({ busy: false })
        }
      }
    },
    change(this: Binding, e: Event) {
      const v = this.context
      if (!v || this.busy) return
      const { field, action } = e.currentTarget.dataset
      const value = e.detail.checked ?? e.detail.value
      const text = value == null ? '' : String(value)
      if (typeof value === 'boolean') v.fill({}, { [field]: value })
      else v.fill({ [field]: text })
      if (action) void this.perform(action, { field, value: text })
    },
    act(this: Binding, e: Event) {
      const data = e.currentTarget.dataset
      const run = () => void this.perform(data.action, data)
      if (data.confirm) {
        this.pending = run
        this.setData({ confirm: t(data.confirm) })
      } else run()
    },
    accept(this: Binding) {
      const fn = this.pending
      this.pending = undefined
      this.setData({ confirm: '' })
      fn?.()
    },
    cancel(this: Binding) {
      this.pending = undefined
      this.setData({ confirm: '' })
    },
    retry(this: Binding) {
      if (!this.context) return this.start()
      void this.perform('load')
    },
    runErrorAction(this: Binding) {
      const action = this.errorAction
      if (!action) return
      const school =
        action.params?.school || this.context?.school || this.query?.school || session.school
      go(action.route, { ...(action.params ?? {}), school })
    },
    link(this: Binding, e: Event) {
      const { route, kind, code, ...params } = e.currentTarget.dataset
      const school = params.school || this.context?.school || session.school
      if (name === 'upload' && route === 'legalReading') this.reading = true
      if (route)
        go(route, { ...params, school, ...(kind ? { kind } : {}), ...(code ? { code } : {}) })
      else openTarget(kind, code, school, params.id)
    },
  }
}
