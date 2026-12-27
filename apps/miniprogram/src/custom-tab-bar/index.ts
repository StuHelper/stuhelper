import { creationActions, go, isTab, tabs } from '../runtime/routes'
import { observeUI, t, ui } from '../runtime/i18n'
import { observeSession, session } from '../runtime/session'
import { currentTabHost, observeTabHost } from '../runtime/tab-host'

function menu() {
  const items = tabs().map((item) => ({ ...item, wide: false }))
  if (creationActions().length) {
    const center = items.filter(({ value }) => value === 'discover' || value === 'catalog').length
    // If just one optional tab is available, balance the two sides of the action.
    if (items.length === 3) items[center === 1 ? 0 : 2].wide = true
    items.splice(center, 0, { value: 'create', name: t('nav.create'), icon: 'add', wide: false })
  }
  return items
}

type TabBar = { sync(): void; setData(data: object): void; detach?: () => void }
Component({
  options: { styleIsolation: 'apply-shared' },
  data: {
    current: 'discover',
    hidden: true,
    items: [] as ReturnType<typeof menu>,
    dir: ui.dir,
    themeClass: ui.theme,
    unread: 0,
  },
  lifetimes: {
    attached(this: TabBar) {
      const offHost = observeTabHost((host) => {
        this.setData(host ? { current: host.current, hidden: host.hidden } : { hidden: true })
      })
      const offUI = observeUI(() => this.sync())
      const offSession = observeSession(() => this.sync())
      this.detach = () => {
        offHost()
        offUI()
        offSession()
      }
      this.sync()
    },
    detached(this: TabBar) {
      this.detach?.()
    },
  },
  methods: {
    sync() {
      this.setData({
        items: menu(),
        dir: ui.dir,
        themeClass: ui.theme,
        unread: session.unreadStatus === 'ready' ? (session.unreadCount ?? 0) : 0,
      })
    },
    select(e: WechatMiniprogram.TouchEvent) {
      const host = currentTabHost()
      if (!host || host.hidden) return
      const { route } = e.currentTarget.dataset
      if (route === 'create') return host.compose()
      if (route === host.current) return host.retap()
      if (isTab(route)) go(route)
    },
  },
})
