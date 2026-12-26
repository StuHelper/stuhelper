import { HttpError } from '@stuhelper/client-core'
import { screen } from '../runtime/page'
import { api, login } from '../runtime/http'
import { miniProgramExtensions } from '../runtime/extensions'
import { go, menu } from '../runtime/routes'
import { session } from '../runtime/session'

Page(
  screen('auth', ({ set, form }) => {
    async function authenticate(wechat: boolean) {
      const { username, password, bind } = form
      const code = wechat ? (await wx.login()).code : ''
      await login(() =>
        wechat
          ? api().POST('/api/v1/auth/wechat/login', {
              body: { code, bind_code: bind || undefined },
            })
          : api().POST('/api/v1/auth/tokens', {
              body: { username, password, client_kind: 'miniprogram' },
            }),
      )
      if (!session.principal) throw new HttpError(401, 'unauthorized')
      go(session.principal.consent_required ? 'consent' : 'discover', {}, true)
    }
    return {
      async load() {
        session.capabilities = (await api().GET('/api/v1/system/capabilities')).data?.enabled ?? []
        set({
          entries: menu(
            miniProgramExtensions().flatMap((ext) => (ext.authEntries ?? []).map((e) => e.route)),
          ),
          wechat: session.capabilities.includes('auth.wechat_mp'),
          local: session.capabilities.includes('auth.local'),
        })
      },
      wechat: () => authenticate(true),
      local: () => authenticate(false),
    }
  }),
)
