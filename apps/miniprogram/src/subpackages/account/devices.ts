import { formatInstant, HttpError } from '@stuhelper/client-core'
import { screen } from '../../runtime/page'
import { http } from '../../runtime/http'
import { t, ui } from '../../runtime/i18n'
import { session, type Schema } from '../../runtime/session'

Page(
  screen('devices', (v) => {
    const { signal } = v
    const api = () => http.api(undefined, { requireNoStore: true })
    const owner = session.principal?.id
    const epoch = session.sessionEpoch
    let visibleCount = 20
    let items: Schema['DeviceSession'][] = []
    let timer: ReturnType<typeof setTimeout> | undefined

    function active() {
      return !signal.aborted && session.foreground && owner && session.principal?.id === owner &&
        epoch === session.sessionEpoch && !session.principal.consent_required
    }
    function canBind() {
      return !!active() && !session.principal?.closure_effective_at &&
        session.capabilities.includes('auth.wechat_mp')
    }
    function forget() {
      clearTimeout(timer)
      timer = undefined
      if (!signal.aborted) v.set({ code: '' })
    }
    signal.addEventListener('abort', forget)
    function project() {
      if (!canBind()) forget()
      v.set({
        wechat: canBind(),
        others: items.some((d) => !d.current),
        more: items.length > visibleCount,
        items: items.slice(0, visibleCount).map((d) => ({
          id: d.id,
          current: d.current,
          client_kind: d.client_kind,
          label: [d.device_label, t('devices.' + d.client_kind)].filter(Boolean).join(' · '),
          period: [d.created_at, d.expires_at].map((date) => formatInstant(date, ui.loadedLocale)).join(' – '),
        })),
      })
    }
    async function load() {
      forget()
      visibleCount = 20
      items = []
      project()
      items = (await api().GET('/api/v1/auth/sessions', { signal })).data ?? []
      if (active()) project()
    }
    return {
      load,
      project,
      more() {
        if (!active() || visibleCount >= items.length) return
        visibleCount += 20
        project()
      },
      async revoke({ id }) {
        if (!active() || !id || !items.some((d) => d.id === id && !d.current)) return
        forget()
        await api().DELETE('/api/v1/auth/sessions/{id}', { params: { path: { id } }, signal })
        if (active()) await load()
      },
      async others() {
        if (!active() || !items.some((d) => !d.current)) return
        forget()
        await api().POST('/api/v1/auth/sessions/revoke-others', { signal })
        if (active()) await load()
      },
      async bind() {
        forget()
        if (!canBind()) return
        const { data } = await api().POST('/api/v1/auth/wechat/bind-code', { signal })
        if (!canBind()) return
        if (!data?.bind_code || !Number.isSafeInteger(data.expires_in) || data.expires_in <= 0 ||
            data.expires_in > 2147483) throw new HttpError(422, 'invalid')
        v.set({ code: data.bind_code })
        timer = setTimeout(forget, data.expires_in * 1000)
      },
    }
  }),
)
