import { creationActions, go, tabs } from '../runtime/routes'
import { observeUI, t, ui } from '../runtime/i18n'
import { observeSession, session } from '../runtime/session'

type Root = ReturnType<typeof getCurrentPages>[number] & { compose(): void; retap(): void }
function current() {
  return getCurrentPages().slice(-1)[0] as Root
}
type TabBar = { sync(): void; detach?: () => void }
Component({
  options: { styleIsolation: 'apply-shared' },
  data: { current: 'discover', dir: ui.dir, theme: ui.theme },
  lifetimes: {
    attached(this: TabBar) {
      const offUI = observeUI(() => this.sync())
      const offSession = observeSession(() => this.sync())
      this.detach = () => {
        offUI()
        offSession()
      }
      this.sync()
    },
    detached(this: TabBar) {
      this.detach?.()
    },
  },
  pageLifetimes: {
    show() {
      this.sync()
    },
  },
  methods: {
    sync() {
      const items = tabs()
      const center = items.filter(
        (item) => item.value === 'discover' || item.value === 'catalog',
      ).length
      if (creationActions().length)
        items.splice(center, 0, { value: 'create', name: t('nav.create'), icon: 'add' })
      this.setData({
        items,
        current: current()?.route.split('/').pop(),
        dir: ui.dir,
        theme: ui.theme,
        unread: session.unreadCount,
      })
    },
    select(e: WechatMiniprogram.TouchEvent) {
      const { route } = e.currentTarget.dataset
      if (route === 'create') return current().compose()
      if (route === this.data.current) return current().retap()
      go(route)
    },
  },
})
