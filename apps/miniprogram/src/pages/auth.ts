import { finishAuthentication } from '../runtime/boot'
import { HttpError } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api, login } from '../runtime/http'
import { miniProgramExtensions } from '../runtime/extensions'
import { languages, setLocale, t, ui, type Locale } from '../runtime/i18n'
import { allowed, has } from '../runtime/routes'
import { onClear, session } from '../runtime/session'

const initial = () => ({ model: { entries: [], wechat: false, local: false, showPassword: false } })

Page(
  screen('auth', ({ set, form, fill, signal }) => {
    let bindOpen = false
    let showPassword = false
    let loaded = false
    const off = onClear((reason) => {
      if (!signal.aborted && (reason === 'background' || reason === 'denied')) {
        showPassword = false
        fill({ password: '', bind: '' })
        set({ showPassword })
      }
    })
    signal.addEventListener('abort', off)
    function project() {
      set({
        languages,
        locale: ui.loadedLocale,
        language: languages.find((l) => l.value === ui.loadedLocale)?.name,
        entries: loaded ? miniProgramExtensions().flatMap((ext) =>
          (ext.authEntries ?? [])
            .filter((e) => (!e.capability || has(e.capability)) && allowed(e.route))
            .map((e) => ({ value: e.route, name: t(e.label) })),
        ) : [],
      })
    }
    async function authenticate(wechat: boolean) {
      const enabled = () => has(wechat ? 'auth.wechat_mp' : 'auth.local') && session.foreground
      if (!enabled()) return
      const { username, password } = form
      const bind = bindOpen ? form.bind?.trim() : ''
      if (wechat && bind && bind.length > 256) throw new HttpError(422, 'invalid')
      const code = wechat ? (await wx.login()).code : ''
      signal.throwIfAborted()
      if (!enabled()) return
      if (wechat && !code) throw new HttpError(422, 'invalid')
      await login(() =>
        wechat
          ? api().POST('/api/v1/auth/wechat/login', {
              body: { code, bind_code: bind || undefined },
            })
          : api().POST('/api/v1/auth/tokens', {
              body: { username, password, client_kind: 'miniprogram' },
            }),
      )
      signal.throwIfAborted()
      if (!session.principal) throw new HttpError(401, 'unauthorized')
      await finishAuthentication()
    }
    return {
      project,
      toggleBind() {
        bindOpen = !bindOpen
        if (!bindOpen) fill({ bind: '' })
        set({ bindOpen })
      },
      togglePassword() {
        showPassword = !showPassword
        set({ showPassword })
      },
      chooseLanguage() { set({ choosing: true }) },
      dismissLanguage() { set({ choosing: false }) },
      async language({ value }) {
        if (!languages.some((l) => l.value === value)) return
        set({ choosing: false })
        await setLocale(value as Locale)
      },
      async load() {
        project()
        const { data } = await api().GET('/api/v1/system/capabilities', { signal })
        signal.throwIfAborted()
        if (
          !data ||
          (data.enabled !== null &&
            (!Array.isArray(data.enabled) ||
              data.enabled.some((name) => typeof name !== 'string')))
        )
          throw new TypeError('Invalid capability list')
        session.capabilities = data.enabled ?? []
        loaded = true
        project()
        set({
          wechat: has('auth.wechat_mp'),
          local: has('auth.local'),
        })
      },
      wechat: () => authenticate(true),
      local: () => authenticate(false),
    }
  }, { initial }),
)
