import {
  HttpError,
  isTerminalDenial,
  type TerminalDenial,
  VIOLATION_CATEGORIES,
  wechatErrorCode,
} from '@stuhelper/client-core'
import { ScrollHost } from './scroll-host'
import { ready, retryBoot } from './boot'
import { observeSession, selectSchool, onClear, session, type Schema } from './session'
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
import { PreviewFiles, choose, cancelled } from './files'
import { api, cancelChallenge, mutation, onDenialConfirmed } from './http'
import {
  bindTabHost,
  releaseTabHost,
  showSheet,
  hideSheet,
  finishSheet,
  type PanelClose,
} from './tab-host'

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
  locale: string
  form: Fields
  flags: Record<string, boolean>
  memory: Map<string, unknown>
}
function view(
  page: Binding,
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
    signal.throwIfAborted()
    Object.assign(form, fields)
    Object.assign(flags, checks)
    const patch: Data = {}
    for (const [prefix, delta] of [['form', fields], ['flags', checks]] as const) {
      if (Object.keys(delta).some((key) => /[.\[\]]/.test(key))) {
        patch[prefix] = prefix === 'form' ? form : flags
      } else {
        for (const [key, value] of Object.entries(delta)) patch[prefix + '.' + key] = value
      }
    }
    page.setData(Object.keys(patch).length ? patch : { form, flags })
  }
  return {
    query,
    drawer(open: boolean, onDismiss?: () => void) {
      signal.throwIfAborted()
      if (open) showSheet(page, 'options', onDismiss)
      else hideSheet(page, 'options')
    },
    scroll: new ScrollHost(page, signal, saved?.scrollTop),
    memory: saved?.memory ?? new Map<string, unknown>(),
    form,
    flags,
    set,
    select,
    fill,
    clearFlags(fields: Fields = {}) {
      for (const key of Object.keys(flags)) delete flags[key]
      Object.assign(form, fields)
      fill()
    },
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
      } catch (error) {
        if (cancelled(error)) return null
        throw error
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
export function visibleFavorite(item: Schema['FavoriteItem']) {
  return item.target_kind === 'wiki' && !item.available
    ? { ...item, title_snapshot: '', target_code: '' }
    : item
}
export async function favorite(v: View, kind: Exclude<Schema['FavoriteItem']['target_kind'], 'wiki'>, id: string) {
  const { sessionEpoch, schoolEpoch, denialEpoch } = session
  const current = () =>
    !v.signal.aborted && session.foreground &&
    sessionEpoch === session.sessionEpoch && schoolEpoch === session.schoolEpoch &&
    denialEpoch === session.denialEpoch && allowed('favorites') &&
    !session.principal?.consent_required && !session.principal?.closure_effective_at
  if (!current()) return
  // Setting an existing target without a folder would move it to the default folder.
  const { data } = await api().GET('/api/v1/favorites/items', {
    params: { query: { kind, target_ids: id, limit: 1 } },
    signal: v.signal,
  })
  if (!current()) return
  if (data!.items.some((row) => row.target_kind === kind && row.target_id === id))
    return go('favorites', { kind, target_id: id })
  await api().POST('/api/v1/favorites/targets/set', {
    params: mutation(),
    body: { target_kind: kind, target_id: id },
    signal: v.signal,
  })
  if (current()) v.done('favorites.saved')
}

interface Handlers {
  load: Handler
  [name: string]: Handler
}
export interface Binding {
  renderer?: 'webview' | 'skyline'
  query: Params
  visible?: boolean
  offSession?: () => void
  offConfirmed?: () => void
  denial?: { signal: AbortSignal; token?: TerminalDenial }
  recovery?: AbortController
  uiUpdate?: object
  failure?: { key: string; action?: MiniProgramErrorAction; eligibility?: boolean }
  compose(): void
  chooseSchool(): void
  retap(): void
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
  edits?: Pick<Retained, 'form' | 'flags'>
  resumeEditor?: Pick<Retained, 'form' | 'flags'>
  createSelectorQuery?(): WechatMiniprogram.SelectorQuery
  setData(data: Data, ready?: () => void): void
}
export type LoadState = 'loading' | 'ready' | 'error'
function phase(loadState: LoadState) {
  return { loadState, loading: loadState === 'loading', ready: loadState === 'ready' }
}
export interface ScreenOptions {
  incremental?: boolean
  initial?: () => { model?: Data; form?: Fields; flags?: Record<string, boolean> }
  /** Public navigation only, rebuilt without any retained business data. */
  publicModel?: () => Data
  /** Only the visible workbench may restore its separately authorized summary. */
  recoverWaiting?: (scope: { school: string; signal: AbortSignal }) => Promise<Data>
}
function unreadProjection() {
  const count = session.unreadStatus === 'ready' ? session.unreadCount : null
  return {
    unreadKnown: count !== null,
    unread: count ?? 0,
    unreadLabel: count !== null ? t('notifications.unreadCount', { count }) : '',
    unreadError: session.unreadError ? t('error.' + session.unreadError) : '',
  }
}
const blank = () => ({
  ...phase('loading'),
  scrollTop: 0,
  scrollAnchor: '',
  refreshing: false,
  school: '',
  schoolName: '',
  placeholder: '',
  q: '',
  options: [] as unknown[],
  missingSchool: true,
  bells: false,
  searchable: false,
  scheduleEnabled: false,
  schoolError: '',
  unreadError: '',
  unreadKnown: false,
  model: {},
  form: {},
  flags: {},
  error: '',
  errorAction: null as MiniProgramErrorAction | null,
  eligibility: false,
  confirm: '',
  busy: false,
  active: false,
  unread: 0,
  unreadLabel: '',
  caps: {},
  guest: true,
  closing: false,
})
// Long articles can exceed the JSCore bridge's per-call limit. Split only large
// arrays/objects, and keep subsequent controls independent of the article body.
function patchModel(page: Binding, patch: Data, ready?: () => void) {
  const encoder = new TextEncoder()
  const context = page.context
  const batches: Data[] = []
  let batch: Data = {}
  let size = 0
  function add(path: string, value: unknown) {
    const length = encoder.encode(JSON.stringify(value) ?? '').byteLength + path.length + 5
    if (size + length > 192000 && size) {
      batches.push(batch)
      batch = {}
      size = 0
    }
    if (length > 192000 && value && typeof value === 'object') {
      const array = Array.isArray(value)
      batches.push({ [path]: array ? [] : {} })
      for (const [key, child] of Object.entries(value))
        add(array ? path + '[' + key + ']' : path + '.' + key, child)
    } else {
      batch[path] = value
      size += length
    }
  }
  const entries = Object.entries(patch)
  for (const [key, value] of entries) {
    // Dotted keys already refer to a field in the caller's model.
    if (!key.includes('.') && page.model) page.model[key] = value
    add('model.' + key, value)
  }
  if (size) batches.push(batch)
  function send(index: number) {
    if (page.context !== context || context?.signal.aborted) return
    if (index && entries.some(([key, value]) => !key.includes('.') && page.model?.[key] !== value)) return
    if (index === batches.length) return ready?.()
    page.setData(batches[index], () => send(index + 1))
  }
  send(0)
}

function projectFailure(page: Binding) {
  const failure = page.failure
  if (!failure) return {}
  const action = failure.action
  const resolved = action
    ? {
        ...action,
        label: t(action.label),
        ...(action.message ? { message: t(action.message) } : {}),
      }
    : undefined
  page.errorAction = resolved
  return { error: resolved?.message || t(failure.key), errorAction: resolved ?? null, eligibility: !!failure.eligibility }
}
function fail(page: Binding, error: unknown, v: View, name: string, load: boolean) {
  let action: MiniProgramErrorAction | undefined
  if (error instanceof HttpError) {
    const slug = error.meta?.readingSlug
    action =
      error.code === 'reading_required' && slug
        ? { route: 'legalReading', params: { slug }, label: 'legal.readFull' }
        : resolveExtensionHttpError(error, { school: v.school, route: name, query: v.query })
  } else if (!(error instanceof Error && error.name === 'AbortError')) {
    console.error('Mini program page failed', error)
  }
  page.failure = {
    key: 'error.' + wechatErrorCode(error),
    action,
    eligibility: name === 'discover' && error instanceof HttpError &&
      error.status === 403 && !!error.meta?.eligibilityMissing?.length,
  }
  page.setData({ active: true, ...(load ? phase('error') : {}), ...projectFailure(page) })
}

type Section = { top: number; bottom: number }
function updateUI(page: Binding, name: string, patch: Data) {
  const v = page.context
  const token = (page.uiUpdate = {})
  const current = () => page.visible && page.uiUpdate === token && page.context === v
  const measure = (done: (sections: Section[]) => void) => {
    const query = page.createSelectorQuery?.()
    if (!query?.selectAll) return done([])
    query.selectAll('.stack .group, .stack .strong, .stack .card').boundingClientRect()
    query.exec(([sections]) => done(sections ?? []))
  }
  const apply = (sections: Section[]) => {
    if (!current()) return
    const index = sections.findIndex((section) => section.bottom > 0)
    const top = v?.scroll.readPosition()
    // Page-specific labels are a synchronous projection, never a new load.
    page.handlers?.project?.({})
    page.setData(patch, () => {
      if (!current() || index < 0 || !v || !top) return
      measure((next) => {
        if (!current() || !next[index] || v.scroll.readPosition() !== top) return
        const offset = next[index].top - sections[index].top
        if (offset) v.scroll.restorePosition(top + offset)
      })
    })
  }
  if (name === 'settings' && v?.scroll.readPosition()) measure(apply)
  else apply([])
}

// Native viewers and pickers temporarily obscure the page without navigating away.
export function screen(name: AnyRoute, setup: (v: View) => Handlers, options: ScreenOptions = {}) {
  const firstFrame = () => {
    const initial = options.initial?.()
    return {
      form: {
        q: '',
        school: '',
        ...(name === 'auth' ? { username: '', password: '', bind: '' } : {}),
        ...initial?.form,
      },
      flags: { ...initial?.flags },
      model: { placeholder: '', options: [], ...initial?.model },
    }
  }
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
    ...unreadProjection(),
    school: session.school,
    schoolError: session.schoolError ? t('error.' + session.schoolError) : '',
    caps: Object.fromEntries(session.capabilities.map((key) => [key, true])),
  })
  return {
    data: {
      ...blank(),
      ...firstFrame(),
      panel: 'none',
      panelId: 0,
      compose: false,
      selecting: false,
      ...ui,
      heading: initial ? t(initial.title) : '',
      home: root,
      routeName: name,
    },
    onLoad(this: Binding, query: Params) {
      this.query = Object.fromEntries(Object.entries(query).map(([k, v]) => [k, safeDecode(v)]))
      this.unsubscribe = onClear((reason, denial) => {
        const sensitive = meta(name)?.sensitive
        if (reason === 'background' || reason === 'forbidden') {
          if (reason === 'background' && this.context?.picking) return
          if (authentication() && !sensitive) return
          if (reason === 'background' && !root && !sensitive && name !== 'notifications') return
          const signal = this.context?.signal
          const priorAction = !signal && this.failure?.action ? this.failure : undefined
          this.reset()
          if (reason === 'forbidden' && this.visible) {
            if (signal) this.denial = { signal, token: denial }
            this.failure = priorAction ?? { key: 'error.forbidden' }
            const model =
              name === 'subject'
                ? { homepage: null, homepagePhoto: '', revealContacts: false }
                : (options.publicModel?.() ?? {})
            this.setData({
              ...shell(),
              active: true,
              model,
              ...phase('error'),
              ...projectFailure(this),
            })
          }
          return
        }
        if (authentication() && !sensitive) return
        if (reason === 'school' && !root && meta(name)?.root === 'account') {
          this.denial = undefined
          return
        }
        const refused = !!this.denial
        if (root || reason === 'school') this.query = {}
        this.reset()
        if (!this.visible) return
        if (
          reason === 'access' &&
          session.principal?.consent_required &&
          !meta(name)?.consentExempt
        )
          return go(name, this.query, true)
        if (reason === 'access' && name === 'triage' && !allowed(name)) return go('me')
        if (reason === 'access' && refused) {
          this.failure = { key: 'error.forbidden' }
          return this.setData({
            ...shell(),
            active: true,
            ...phase('error'),
            ...projectFailure(this),
          })
        }
        if (reason === 'denied' && !root) return go('auth', {}, true)
        if (reason === 'school' && !root) return
        if ((root || reason !== 'session') && !(name === 'consent' && reason === 'access'))
          this.start()
      })
      if (name === 'me' && options.recoverWaiting) {
        const recover = options.recoverWaiting
        this.offConfirmed = onDenialConfirmed(async (denial) => {
          if (this.denial?.token !== denial || !this.visible || !allowed('triage')) return
          const controller = (this.recovery = new AbortController())
          const { signal } = controller
          const school = session.school
          await recover({ school, signal })
            .then((data) => {
              if (!signal.aborted && this.visible && allowed('triage', school))
                this.setData({ model: { ...options.publicModel?.(), ...data } })
            })
            .catch((error) => {
              if (!signal.aborted)
                this.setData({ 'model.waitingError': t('error.' + wechatErrorCode(error)) })
            })
        })
      }
      this.unobserve = observeUI(() => {
        if (this.visible)
          updateUI(this, name, {
            ...ui,
            ...shell(),
            heading: t(meta(name)!.title),
            ...projectFailure(this),
            ...(!this.context && this.failure && options.publicModel ? { model: options.publicModel() } : {}),
          })
      })
      if (root || name === 'notifications')
        this.offSession = observeSession(() => this.setData(unreadProjection()))
    },
    onShow(this: Binding) {
      this.visible = true
      if (isTab(name)) bindTabHost(this, name)
      if (!this.context && this.failure && !this.reading) return
      this.reading = false
      if (this.context?.viewing) this.context.files.clear()
      if (this.context) return
      this.start()
    },
    onHide(this: Binding) {
      if (!root || releaseTabHost(this)) cancelChallenge()
      if (this.context?.picking || this.context?.viewing) return
      this.visible = false
      if (this.reading) return
      if (!root || !this.context || !this.model) return this.reset()
      const { form, flags, memory } = this.context
      this.retained = {
        form: { ...form },
        flags: { ...flags },
        memory,
        scrollTop: this.context.scroll.readPosition(),
        locale: ui.loadedLocale,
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
        'model.preview': null,
        'model.images': {},
      })
    },
    onUnload(this: Binding) {
      if ((!root || releaseTabHost(this)) && this.visible) cancelChallenge()
      if (
        (authentication() && !session.principal) ||
        (name === 'consent' && session.principal?.consent_required)
      )
        cancelIntent()
      this.visible = false
      this.unsubscribe?.()
      this.offSession?.()
      this.offConfirmed?.()
      this.unobserve?.()
      this.unsubscribe = undefined
      this.query = {}
      this.reset()
    },
    reset(this: Binding) {
      if (root) hideSheet(this)
      this.recovery?.abort()
      this.recovery = undefined
      this.uiUpdate = this.failure = this.denial = undefined
      this.edits = this.resumeEditor = undefined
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
      const input = this.resumeEditor
      if (saved && saved.locale !== ui.loadedLocale) {
        // A hidden tab may reuse user input but not a translated query result.
        saved.memory.clear()
        this.model = undefined
      }
      if (!saved) this.reset()
      this.retained = undefined
      const frame = firstFrame()
      const model = this.model ?? frame.model
      this.model = model
      const v = view(
        this,
        this.query,
        (data, ready) => {
          if (!options.incremental) Object.assign(model, data)
          if (options.incremental) patchModel(this, data, ready)
          else if ((name === 'feed' || name === 'discover') && Object.hasOwn(data, 'images'))
            this.setData({ 'model.images': data.images }, ready)
          else this.setData({ model }, ready)
        },
        () => this.createSelectorQuery?.() ?? wx.createSelectorQuery(),
        saved,
      )
      if (!saved) {
        Object.assign(v.form, frame.form)
        Object.assign(v.flags, frame.flags)
      }
      this.context = v
      if (input) {
        this.edits = this.resumeEditor = input
        v.fill(input.form, input.flags)
      }
      void ready
        .then(() => {
          if (v.signal.aborted) return
          const current = meta(name)!
          v.school = v.query.school || session.school
          this.setData({
            ...ui,
            ...shell(),
            model,
            form: v.form,
            flags: v.flags,
            heading: t(current.title),
            home: root,
            active: true,
          })
          if (!enabled(name, v.school)) {
            this.failure = { key: 'notFound.disabled' }
            this.setData({ ...phase('error'), ...projectFailure(this) })
            return
          }
          if (
            (current.member && !session.principal) ||
            (session.principal?.consent_required &&
              !current.consentExempt) ||
            (current.requireSchool && !v.school)
          ) {
            go(name, v.query, true)
            return
          }
          if (!allowed(name, v.school)) {
            this.failure = { key: 'error.forbidden' }
            return this.setData({ ...phase('error'), ...projectFailure(this) })
          }
          if (
            root &&
            !session.school &&
            session.schools.length > 1 &&
            name !== 'me' &&
            (!saved || pendingIntent())
          )
            this.chooseSchool()
          this.handlers = setup(v)
          void this.perform(
            saved &&
              saved.locale === ui.loadedLocale &&
              Object.hasOwn(this.handlers, 'resume') &&
              !target
              ? 'resume'
              : 'load',
          )
        })
        .catch((error) => {
          if (v.signal.aborted) return
          this.reset()
          fail(this, error, v, name, true)
        })
    },
    onPageScroll(this: Binding, { scrollTop }: { scrollTop: number }) {
      if (this.renderer !== 'skyline') this.context?.scroll.record(scrollTop)
    },
    onPullDownRefresh(this: Binding) {
      if (this.renderer !== 'skyline') return this.context?.scroll.startRefresh()
    },
    onReachBottom(this: Binding) {
      if (this.renderer !== 'skyline') void this.context?.scroll.requestNextPage()
    },
    onHostScroll(this: Binding, event: WechatMiniprogram.CustomEvent<{ scrollTop: number }>) {
      if (this.renderer === 'skyline') this.context?.scroll.record(event.detail.scrollTop)
    },
    onHostRefresh(this: Binding) {
      if (this.renderer === 'skyline') return this.context?.scroll.startRefresh()
    },
    onHostLower(this: Binding) {
      if (this.renderer === 'skyline') void this.context?.scroll.requestNextPage()
    },
    retap(this: Binding) {
      this.context?.scroll.scrollToTop()
    },
    login(this: Binding) {
      signIn(name, {
        ...this.query,
        section: this.context?.form.section ?? '',
        channel: this.context?.form.channel ?? '',
        tab: this.context?.form.kind ?? '',
      })
    },
    openSidebar(this: Binding) {
      showSheet(this, 'sidebar')
    },
    closeSidebar(this: Binding) {
      hideSheet(this, 'sidebar')
    },
    compose(this: Binding) {
      showSheet(this, 'compose')
    },
    closeCompose(this: Binding, e?: { detail?: { id?: number } }) {
      hideSheet(this, 'compose', e?.detail?.id)
    },
    measureNavbar(this: Binding, event: { detail: { height: number } }) {
      this.setData({ navbarHeight: event.detail.height })
    },
    chooseSchool(this: Binding) {
      showSheet(this, 'school')
    },
    dismissSchool(this: Binding, e?: { detail?: { id?: number } }) {
      if (hideSheet(this, 'school', e?.detail?.id)) cancelIntent()
    },
    schoolSelected(
      this: Binding,
      e: WechatMiniprogram.CustomEvent<{ school: string; id?: number }>,
    ) {
      if (!hideSheet(this, 'school', e.detail.id)) return
      selectSchool(e.detail.school)
      if (pendingIntent()) restoreIntent()
    },
    panelClosed(this: Binding, e: PanelClose) {
      finishSheet(this, e)
    },
    async perform(this: Binding, action: string, data: Params = {}) {
      const v = this.context
      if (this.busy || !v || !this.handlers || !Object.hasOwn(this.handlers, action)) return
      const load = action === 'load' || action === 'resume'
      // Only explicit user changes can survive a confirmed reading challenge.
      // A server response, preview, or prior handler is never retained for it.
      const input = name === 'editor' && action === 'publish' ? this.edits : undefined
      this.busy = true
      this.failure = this.errorAction = undefined
      this.setData({ busy: true, error: '', errorAction: null, eligibility: false, ...(load ? phase('loading') : {}) })
      try {
        await this.handlers[action](data)
        if (load && this.context === v) {
          if (this.resumeEditor) {
            v.fill(this.resumeEditor.form, this.resumeEditor.flags)
            await this.handlers.restored?.({})
            this.resumeEditor = undefined
          }
          this.setData(phase('ready'), () => {
            if (this.context === v) this.handlers?.rendered?.({})
          })
        }
      } catch (e) {
        const source = this.denial
        const cleared = v.signal.aborted
        if (
          cleared &&
          !(
            this.visible &&
            source?.signal === v.signal &&
            isTerminalDenial(e) &&
            e.denial === source.token
          )
        )
          return
        if (
          name === 'editor' &&
          action === 'publish' &&
          e instanceof HttpError &&
          e.code === 'reading_required' &&
          e.meta?.readingSlug
        ) {
          try {
            const opened = await go('legalReading', { slug: e.meta.readingSlug, school: v.school }, 'preserve')
            if (!opened) return fail(this, e, v, name, load)
            this.reading = true
            this.resumeEditor = input
          } catch {
            this.reading = false
            if (this.visible) fail(this, e, v, name, load)
          }
          return
        }
        if (cleared) return fail(this, e, v, name, true)
        if (e instanceof HttpError && e.status === 409 && this.handlers?.conflict) {
          try {
            await this.handlers.conflict({})
          } catch (failure) {
            if (!v.signal.aborted) fail(this, failure, v, name, load)
            return
          }
        }
        if (!v.signal.aborted) fail(this, e, v, name, load)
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
      if (name === 'editor') {
        const edits = (this.edits ??= { form: {}, flags: {} })
        if (typeof value === 'boolean') edits.flags[field] = value
        else edits.form[field] = text
      }
      if (typeof value === 'boolean') v.fill({}, { [field]: value })
      else v.fill({ [field]: text })
      if (action) void this.perform(action, { field, value: text })
    },
    submitSearch(this: Binding, e: Event) {
      const { field, submit } = e.currentTarget.dataset
      if (this.busy || !this.context) return
      if (typeof e.detail.value === 'string') this.context.fill({ [field]: e.detail.value })
      return this.perform(submit)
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
      if (!this.context || !this.handlers) {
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
    async link(this: Binding, e: Event) {
      const { route, kind, code, params: staticParams, ...params } = e.currentTarget.dataset
      const school = params.school || this.context?.school || session.school
      if (route) {
        const preserve = name === 'upload' && (route === 'legalReading' || route === 'resource')
        const target = {
          ...staticParams, ...params, school,
          ...(kind ? { kind } : {}),
          ...(code ? { code } : {}),
        }
        if (!preserve) return go(route, target)
        const current = this.context
        if (!current || this.reading) return
        // WeChat can hide the upload page before navigateTo resolves.
        this.reading = true
        try {
          const opened = await go(route, target, 'preserve')
          if (!opened && this.context === current) this.reading = false
        } catch {
          if (this.context !== current) return
          this.reading = false
          if (!current.signal.aborted) current.done('error.internal')
        }
      } else openTarget(kind, code, school, params.id)
    },
  }
}
