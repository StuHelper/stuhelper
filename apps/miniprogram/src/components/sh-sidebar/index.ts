import { enabled, go, slotEntries } from '../../runtime/routes'
import { t } from '../../runtime/i18n'
import type { ShIconName } from '../../runtime/sh-icons.gen'

function shortcut(value: string, key: string, icon: ShIconName, params = {}) {
  return { value, name: t(key), icon, params }
}

function sidebar() {
  const schedule = shortcut('schedule', 'mobile.timetable', 'calendarDays')
  const settings = shortcut('settings', 'nav.settings', 'settings')
  const help = shortcut(enabled('feedback') ? 'feedback' : 'settings', 'mobile.help', 'circleQuestionMark')
  const groups = [
    [...slotEntries('profile.identity'), ...slotEntries('profile.services'), ...slotEntries('home.services')],
    [
      { ...schedule, name: t('home.weekSchedule') },
      shortcut('drafts', 'me.reviews', 'penLine', { section: 'entries' }),
      shortcut('resources', 'mobile.studyFiles', 'folderOpen'),
      shortcut('favorites', 'mobile.folders', 'bookmark'),
      shortcut('wiki', 'search.kinds.wiki', 'bookOpen'),
    ],
    [
      shortcut('settings', 'language.label', 'languages', { section: 'locale' }),
      shortcut('settings', 'account.menu.appearance', 'moon', { section: 'theme' }),
    ],
  ].map((rows, group) => rows.filter((row) => enabled(row.value)).map((row, i) => ({
    ...row, tone: ['blue', 'orange', 'green', 'pink', 'purple', 'cyan', 'indigo'][(i + [2, 0, 5][group]) % 7],
  })))
  return {
    groups: groups.map((rows, key) => ({ key, rows })),
    actions: [schedule, help, settings].filter((row) => enabled(row.value)),
    brand: t('brand.name'),
    switchLabel: t('mobile.switchSchool'),
    top: wx.getWindowInfo().statusBarHeight + 42,
  }
}

type Drawer = {
  data: { visible: boolean; openedId: number }
  timer?: ReturnType<typeof setTimeout>
  closed(): void
  setData(data: object): void
  triggerEvent(name: string, detail?: object): void
}

// Matches .xhs-sidebar's 220ms exit transition plus a buffer when transitionend does not fire.
const leaveFallbackMs = 260

Component({
  properties: {
    visible: { type: Boolean, value: false },
    panelId: { type: Number, value: 0 },
    dir: { type: String, value: 'ltr' },
    school: { type: String, value: '' },
  },
  data: { openedId: 0 },
  lifetimes: {
    detached(this: Drawer) {
      clearTimeout(this.timer)
      this.timer = undefined
    },
  },
  observers: {
    'visible, panelId'(this: Drawer, open: boolean, id: number) {
      if (open) {
        clearTimeout(this.timer)
        this.timer = undefined
        if (id && id === this.data.openedId) return
        this.setData({ ...sidebar(), openedId: id })
      } else if (this.data.openedId && !this.timer) {
        this.timer = setTimeout(() => this.closed(), leaveFallbackMs)
      }
    },
  },
  methods: {
    stopScroll() { return false },
    close() { this.triggerEvent('close') },
    closed(this: Drawer) {
      clearTimeout(this.timer)
      this.timer = undefined
      const { visible, openedId } = this.data
      if (visible || !openedId) return
      this.setData({ openedId: 0 })
      this.triggerEvent('closed', { panel: 'sidebar', id: openedId })
    },
    choose() { this.triggerEvent('choose') },
    open(e: WechatMiniprogram.TouchEvent) {
      if (!this.data.visible) return
      const { route, params } = e.currentTarget.dataset
      this.close()
      go(route, params)
    },
  },
})
