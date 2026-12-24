import { screen } from '../../runtime/page'
import { api } from '../../runtime/http'
import { session } from '../../runtime/session'
Page(
  screen('devices', (v) => {
    async function load() {
      v.set({
        items: (await api().GET('/api/v1/auth/sessions')).data,
        wechat: session.capabilities.includes('auth.wechat_mp'),
      })
    }
    return {
      load,
      async revoke({ id }) {
        await api().DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id } } })
        await load()
      },
      async others() {
        await api().POST('/api/v1/auth/sessions/revoke-others')
        await load()
      },
      async bind() {
        v.set({ code: (await api().POST('/api/v1/auth/wechat/bind-code')).data!.bind_code })
      },
    }
  }),
)
