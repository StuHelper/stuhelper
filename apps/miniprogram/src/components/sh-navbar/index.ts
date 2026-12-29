import { t } from '../../runtime/i18n'
import { go } from '../../runtime/routes'
Component({
  properties: {
    heading: { type: String, value: '' },
    language: { type: String, value: '' },
    dir: { type: String, value: 'ltr' },
    hero: { type: Boolean, value: false },
    back: { type: Boolean, value: false },
    pageName: { type: String, value: '' },
    school: { type: String, value: '' },
    unread: { type: Number, value: 0 },
    unreadKnown: { type: Boolean, value: false },
    bells: { type: Boolean, value: false },
    schedule: { type: Boolean, value: false },
    compare: { type: Boolean, value: false },
    filters: { type: Boolean, value: false },
    member: { type: Boolean, value: false },
    filterCount: { type: Number, value: 0 },
    searchable: { type: Boolean, value: false },
    actionIcon: { type: String, value: '' },
    actionLabel: { type: String, value: '' },
  },
  data: {
    top: 0,
    height: 44,
    rightReserve: 100,
    atRoot: false,
    backLabel: '',
    bellLabel: '',
    searchLabel: '',
    settingsLabel: '',
    editLabel: '',
    menuLabel: '',
    filterLabel: '',
    compareLabel: '',
    scheduleLabel: '',
  },
  lifetimes: {
    attached() {
      this.setData({ atRoot: getCurrentPages().length <= 1 })
      this.measure()
    },
  },
  pageLifetimes: {
    resize() {
      this.measure()
    },
  },
  observers: {
    'heading,school,unread,unreadKnown,dir'() {
      this.setData({
        backLabel: t('common.back'),
        bellLabel: this.data.unreadKnown
          ? t('notifications.unread', { count: this.data.unread })
          : t('notifications.title'),
        searchLabel: t('search.title'),
        settingsLabel: t('nav.settings'),
        menuLabel: t('mobile.tools'),
        filterLabel: t('common.filters'),
        compareLabel: t('mobile.compare'),
        scheduleLabel: t('mobile.timetable'),
        editLabel: t('me.edit'),
      })
    },
  },
  methods: {
    measure() {
      const { windowWidth, statusBarHeight } = wx.getWindowInfo()
      const capsule = wx.getMenuButtonBoundingClientRect()
      const rightReserve = capsule.left > 0 ? Math.max(44, windowWidth - capsule.left + 12) : 100
      const height = Math.max(44, capsule.height + 2 * (capsule.top - statusBarHeight))
      const top = Math.max(statusBarHeight, capsule.top + (capsule.height - height) / 2)
      this.setData({ rightReserve, height, top })
      this.triggerEvent('measure', { height: top + height })
    },
    backToParent() {
      if (getCurrentPages().length > 1) wx.navigateBack()
      else go('discover')
    },
    action() {
      this.triggerEvent('action')
    },
    menu() {
      this.triggerEvent('menu')
    },
    filter() {
      this.triggerEvent('filter')
    },
    choose() {
      this.triggerEvent('choose')
    },
    open(e: WechatMiniprogram.TouchEvent) {
      go(e.currentTarget.dataset.route)
    },
  },
})
