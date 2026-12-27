import { finishAuthentication } from '../runtime/boot'
import { HttpError } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api, login } from '../runtime/http'
import { miniProgramExtensions } from '../runtime/extensions'
import { has, menu } from '../runtime/routes'
import { session } from '../runtime/session'

const initial = () => ({ model: { entries: [], wechat: false, local: false } })

Page(
  screen('auth', ({ set, form, signal }) => {
    async function authenticate(wechat: boolean) {
      const { username, password, bind } = form
      const code = wechat ? (await wx.login()).code : ''
      signal.throwIfAborted()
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
      async load() {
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
        set({
          entries: menu(
            miniProgramExtensions().flatMap((ext) =>
              (ext.authEntries ?? [])
                .filter((e) => !e.capability || has(e.capability))
                .map((e) => e.route),
            ),
          ),
          wechat: has('auth.wechat_mp'),
          local: has('auth.local'),
        })
      },
      wechat: () => authenticate(true),
      local: () => authenticate(false),
    }
  }, { initial }),
)
