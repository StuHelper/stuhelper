import { t } from '../runtime/i18n'
import { screen } from '../runtime/page'
import { api, login } from '../runtime/http'
import { go } from '../runtime/routes'
import { session } from '../runtime/session'

Page(
  screen('auth', ({ set, form }) => {
    async function authenticate(wechat: boolean) {
      const { username, password, bind } = form
      const code = wechat ? (await wx.login()).code : ''
      try {
        await login(() =>
          wechat
            ? api().POST('/api/v1/auth/wechat/login', {
                body: { code, bind_code: bind || undefined },
              })
            : api().POST('/api/v1/auth/tokens', {
                body: { username, password, client_kind: 'miniprogram' },
              }),
        )
        if (session.principal)
          go(session.principal.consent_required ? 'consent' : 'discover', {}, true)
      } catch {
        go('auth', {}, true)
        wx.showToast({ title: t('error.unauthorized'), icon: 'none' })
      }
    }
    return {
      async load() {
        session.capabilities = (await api().GET('/api/v1/system/capabilities')).data?.enabled ?? []
        set({
          wechat: session.capabilities.includes('auth.wechat_mp'),
          local: session.capabilities.includes('auth.local'),
        })
      },
      wechat: () => authenticate(true),
      local: () => authenticate(false),
    }
  }),
)
