import { HttpError, VIOLATION_CATEGORIES } from '@stuhelper/client-core'
import { ready, retryBoot } from './boot'
import { observeSession, selectSchool, onClear, session } from './session'
import { observeUI, t, ui } from './i18n'
import { takeTab, cancelIntent, pendingIntent } from './intent'
import {
  enabled,
  has,
  isTab,
  restoreIntent,
  signIn,
  allowed,
  go,
  meta,
  openTarget,
  type AnyRoute,
} from './routes'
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

interface Retained {
  scrollTop: number
  form: Fields
  flags: Record<string, boolean>
  memory: Map<string, unknown>
}
function view(
  query: Params,
  render: (data: Data, ready?: () => void) => void,
  select: () => WechatMiniprogram.SelectorQuery,
  saved?: Retained,
) {
  const controller = new AbortController()
  const signal = controller.signal
  const files = new PreviewFiles()
  const form: Fields = saved?.form ?? {}
  const flags: Record<string, boolean> = saved?.flags ?? {}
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
    scrollTop: saved?.scrollTop ?? 0,
    memory: saved?.memory ?? new Map<string, unknown>(),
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
interface Binding {
  query: Params
  visible?: boolean
  offSession?: () => void
  retained?: Retained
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
  compose: false,
  selecting: false,
  unread: 0,
  unreadLabel: '',
  caps: {},
  guest: true,
  closing: false,
})
// Native viewers and pickers temporarily obscure the page without navigating away.
export function screen(name: AnyRoute, setup: (v: View) => Handlers) {
  const initial = meta(name)
  const root = isTab(name)
  const authentication = () =>
    name === 'auth' ||
    miniProgramExtensions().some((ext) => ext.authEntries?.some((e) => e.route === name))
  const shell = () => ({
    guest: !session.principal,
    closing: !!session.principal?.closure_effective_at,
    schoolName:
      session.schools.find((s) => s.slug === session.school)?.name || t('home.chooseSchool'),
    missingSchool: !session.school,
    bells: has('notifications'),
    searchable: enabled('search'),
    scheduleEnabled: enabled('schedule'),
    unread: session.unreadCount,
    unreadLabel: t('notifications.unreadCount', { count: session.unreadCount }),
    caps: Object.fromEntries(session.capabilities.map((key) => [key, true])),
  })
  return {
    data: {
      ...blank(),
      ...ui,
      heading: initial ? t(initial.title) : '',
      home: root,
      routeName: name,
    },
    onLoad(this: Binding, query: Params) {
      this.query = Object.fromEntries(Object.entries(query).map(([k, v]) => [k, safeDecode(v)]))
      this.unsubscribe = onClear((reason) => {
        const sensitive = meta(name)?.sensitive
        if (reason === 'background' || reason === 'forbidden') {
          if (!root && !sensitive && name !== 'notifications') {
            if (name === 'post' || name === 'resource')
              this.context?.set({ preview: null, images: [] })
            if (name === 'subject')
              this.context?.set({ homepage: null, homepagePhoto: '', revealContacts: false })
            return
          }
          if (reason === 'background' && this.context?.picking) return
          this.reset()
          if (reason === 'forbidden' && this.visible)
            this.setData({ ...shell(), active: true, error: t('error.forbidden') })
          return
        }
        if (authentication() && !sensitive) return
        if (reason === 'school' && !root && meta(name)?.root === 'account') return
        if (root || reason === 'school') this.query = {}
        this.reset()
        if (!this.visible) return
        if (
          reason === 'access' &&
          session.principal?.consent_required &&
          name !== 'consent' &&
          name !== 'legalReading'
        )
          return go(name, this.query, true)
        if (reason === 'access' && name === 'triage' && !allowed(name)) return go('me')
        if (reason === 'denied' && !root) return go('auth', {}, true)
        if (reason === 'school' && !root) return
        if ((root || reason !== 'session') && !(name === 'consent' && reason === 'access'))
          this.start()
      })
      this.unobserve = observeUI(() => {
        if (this.visible) this.start()
        else this.reset()
      })
      if (root || name === 'notifications')
        this.offSession = observeSession(() => {
          this.setData({
            unread: session.unreadCount,
            unreadLabel: t('notifications.unreadCount', { count: session.unreadCount }),
          })
        })
    },
    onShow(this: Binding) {
      this.visible = true
      this.reading = false
      if (this.context?.viewing) this.context.files.clear()
      if (this.context) return
      this.start()
    },
    onHide(this: Binding) {
      if (this.context?.picking || this.context?.viewing) return
      this.visible = false
      if (this.reading) return
      if (!root || !this.context || !this.model) return this.reset()
      const { form, flags, memory } = this.context
      this.retained = {
        form: { ...form },
        flags: { ...flags },
        memory,
        scrollTop: this.context.scrollTop,
      }
      this.context.clear()
      this.context = this.handlers = this.pending = this.errorAction = undefined
      this.busy = false
      Object.assign(this.model, { preview: null, images: {} })
      this.setData({
        form: this.retained.form,
        flags: this.retained.flags,
        busy: false,
        confirm: '',
        compose: false,
        selecting: false,
        'model.preview': null,
        'model.images': {},
      })
    },
    onUnload(this: Binding) {
      if (
        (authentication() && !session.principal) ||
        (name === 'consent' && session.principal?.consent_required)
      )
        cancelIntent()
      this.visible = false
      this.unsubscribe?.()
      this.offSession?.()
      this.unobserve?.()
      this.unsubscribe = undefined
      this.query = {}
      this.reset()
    },
    reset(this: Binding) {
      this.reading = false
      this.context?.clear()
      this.retained =
        this.context =
        this.handlers =
        this.pending =
        this.model =
        this.errorAction =
          undefined
      this.busy = false
      this.setData(blank())
    },
    start(this: Binding) {
      const target = root ? takeTab(name) : undefined
      if (target) this.query = target
      const saved = this.retained
      if (!saved) this.reset()
      this.retained = undefined
      const model = this.model ?? {}
      this.model = model
      const v = view(
        this.query,
        (patch, ready) => {
          const { form, flags, ...data } = patch
          Object.assign(model, data)
          if (form) this.setData({ form, flags }, ready)
          else if (name === 'feed' && Object.hasOwn(data, 'images'))
            this.setData({ 'model.images': data.images }, ready)
          else this.setData({ model }, ready)
        },
        () => this.createSelectorQuery?.() ?? wx.createSelectorQuery(),
        saved,
      )
      this.context = v
      void ready.then(
        () => {
          if (v.signal.aborted) return
          const current = meta(name)!
          v.school = v.query.school || session.school
          this.setData({ ...ui, ...shell(), heading: t(current.title), home: root, active: true })
          if (!enabled(name)) {
            this.setData({ error: t('notFound.disabled') })
            return
          }
          if (
            (current.member && !session.principal) ||
            (session.principal?.consent_required &&
              name !== 'consent' &&
              name !== 'legalReading') ||
            (current.requireSchool && !v.school)
          ) {
            go(name, v.query, true)
            return
          }
          if (!allowed(name, v.school)) return this.setData({ error: t('error.forbidden') })
          if (
            root &&
            !session.school &&
            session.schools.length > 1 &&
            name !== 'me' &&
            (!saved || pendingIntent())
          )
            this.setData({ selecting: true })
          this.handlers = setup(v)
          void this.perform(
            saved && Object.hasOwn(this.handlers, 'resume') && !target ? 'resume' : 'load',
          )
        },
        (error) => {
          if (!v.signal.aborted) {
            this.reset()
            this.setData({
              active: true,
              error: t('error.' + (error instanceof HttpError ? error.code : 'network')),
            })
          }
        },
      )
    },
    onPageScroll(this: Binding, { scrollTop }: { scrollTop: number }) {
      if (root && this.context) this.context.scrollTop = scrollTop
    },
    async onPullDownRefresh(this: Binding) {
      try {
        await this.perform('load')
      } finally {
        wx.stopPullDownRefresh()
      }
    },
    onReachBottom(this: Binding) {
      if (root && this.model?.more) void this.perform('more')
    },
    retap(this: Binding) {
      wx.pageScrollTo({ scrollTop: 0, duration: 180 })
    },
    login(this: Binding) {
      signIn(name, {
        ...this.query,
        section: this.context?.form.section ?? '',
        channel: this.context?.form.channel ?? '',
        tab: this.context?.form.kind ?? '',
      })
    },
    compose(this: Binding) {
      this.setData({ compose: true, selecting: false })
    },
    closeCompose(this: Binding) {
      this.setData({ compose: false })
    },
    chooseSchool(this: Binding) {
      this.setData({ selecting: true, compose: false })
    },
    dismissSchool(this: Binding) {
      cancelIntent()
      this.setData({ selecting: false })
    },
    schoolSelected(this: Binding, e: WechatMiniprogram.CustomEvent<{ school: string }>) {
      this.setData({ selecting: false })
      selectSchool(e.detail.school)
      if (pendingIntent()) restoreIntent()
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
          if (
            this.visible &&
            this.unsubscribe &&
            !this.context &&
            e instanceof HttpError &&
            e.status === 403
          ) {
            renderError(e, true)
          }
          return
        }
        if (
          name === 'editor' &&
          e instanceof HttpError &&
          e.code === 'reading_required' &&
          e.meta?.readingSlug
        ) {
          // Keep the review mounted below the reader. Session cleanup still applies.
          this.reading = true
          go('legalReading', { slug: e.meta.readingSlug, school: v.school })
          return
        }
        if (e instanceof HttpError && e.status === 409 && this.handlers?.conflict) {
          try {
            await this.handlers.conflict({})
          } catch (failure) {
            if (!v.signal.aborted) renderError(failure)
            return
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
      if (!this.context) {
        retryBoot()
        return this.start()
      }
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
      const { route, kind, code, params: staticParams, ...params } = e.currentTarget.dataset
      const school = params.school || this.context?.school || session.school
      if (name === 'upload' && route === 'legalReading') this.reading = true
      if (route)
        go(route, {
          ...staticParams,
          ...params,
          school,
          ...(kind ? { kind } : {}),
          ...(code ? { code } : {}),
        })
      else openTarget(kind, code, school, params.id)
    },
  }
}
