import { tabs, go, type Route } from '../runtime/routes'
import { observeUI, ui } from '../runtime/i18n'
type TabBar = { sync(): void; unobserve?: () => void }
Component({
  options: { styleIsolation: 'apply-shared' },
  data: { tabs: tabs(), current: 'discover', dir: ui.dir, theme: ui.theme },
  lifetimes: {
    attached(this: TabBar) {
      this.unobserve = observeUI(() => this.sync())
      this.sync()
    },
    detached(this: TabBar) {
      this.unobserve?.()
    },
  },
  pageLifetimes: {
    show() {
      this.sync()
    },
  },
  methods: {
    sync() {
      this.setData({
        current: getCurrentPages().slice(-1)[0]?.route.split('/').pop(),
        tabs: tabs(),
        dir: ui.dir,
        theme: ui.theme,
      })
    },
    select(e: WechatMiniprogram.CustomEvent<{ value: Route }>) {
      go(e.detail.value)
    },
  },
})
