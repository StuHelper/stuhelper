import { HttpError } from '@stuhelper/client-core'
import { api, onChallenge } from '../../runtime/http'
import { session } from '../../runtime/session'
import { t } from '../../runtime/i18n'

type Sheet = {
  data: { visible: boolean; openedId: number }
  close(): void
  off?: () => void
  request?: AbortController
}
Component({
  options: { styleIsolation: 'apply-shared' },
  properties: {
    dir: { type: String, value: 'ltr' },
    visible: { type: Boolean, value: false },
    panelId: { type: Number, value: 0 },
  },
  data: {
    openedId: 0,
    current: '',
    saving: false,
    error: '',
    query: '',
    schools: [] as typeof session.schools,
    member: false,
    title: '',
    searchLabel: '',
    empty: '',
    cancel: '',
    defaultLabel: '',
  },
  lifetimes: {
    attached(this: Sheet) {
      this.off = onChallenge(() => {
        if (this.data.visible) this.close()
      })
    },
    detached(this: Sheet) {
      this.off?.()
      this.request?.abort()
    },
  },
  observers: {
    'visible, panelId'(this: Sheet & { setData(data: object): void }, open: boolean, id: number) {
      if (open ? id === this.data.openedId : !this.data.openedId) return
      this.request?.abort()
      if (!open) return this.setData({ current: '', member: false, query: '', error: '' })
      this.setData({
        openedId: id,
        query: '',
        current: session.school,
        schools: session.schools,
        saving: false,
        error: '',
        member: !!session.principal && !session.principal.closure_effective_at,
        title: t('home.chooseSchool'),
        searchLabel: t('common.search'),
        empty: t('common.noOptionMatch'),
        cancel: t('common.cancel'),
        defaultLabel: t('home.makeDefault'),
      })
    },
  },
  methods: {
    close() {
      this.triggerEvent('close', { id: this.data.openedId })
    },
    closed() {
      const { visible, openedId } = this.data
      if (visible || !openedId) return
      this.setData({ openedId: 0 })
      this.triggerEvent('closed', { panel: 'school', id: openedId })
    },
    search(e: WechatMiniprogram.CustomEvent<{ value: string }>) {
      const query = e.detail.value
      const schools = session.schools.filter((s) =>
        [s.name, s.short_name, s.english_name, s.slug]
          .join(' ')
          .toLowerCase()
          .includes(query.trim().toLowerCase()),
      )
      this.setData({ query, schools })
    },
    choose(e: WechatMiniprogram.TouchEvent) {
      if (!this.data.saving)
        this.triggerEvent('select', {
          school: e.currentTarget.dataset.school,
          id: this.data.openedId,
        })
    },
    async save(
      this: Sheet & { data: { current: string; saving: boolean }; setData(data: object): void },
    ) {
      const { current, saving } = this.data
      if (saving || !current) return
      this.request = new AbortController()
      const { signal } = this.request
      this.setData({ saving: true, error: '' })
      try {
        const { data } = await api().GET('/api/v1/profile/me', { signal })
        if (signal.aborted) return
        await api().PATCH('/api/v1/profile/me', {
          signal,
          body: { expected_revision: data!.profile_revision, preferred_school: current },
        })
        if (!signal.aborted) {
          wx.showToast({ title: t('profile.saved'), icon: 'none' })
          this.close()
        }
      } catch (error) {
        if (!signal.aborted)
          this.setData({
            error: t('error.' + (error instanceof HttpError ? error.code : 'internal')),
          })
      } finally {
        if (!signal.aborted) this.setData({ saving: false })
      }
    },
  },
})
