import { screen } from '../../runtime/page'
import { enabled, has, homeServices } from '../../runtime/routes'
import { campusVisits } from '../../pages/discover-visits'
import { t } from '../../runtime/i18n'

// Public product destinations match Web's app/products.ts. Never take a
// clipboard address from a deep link, event dataset, or a remote response.
const products = {
  campus: ['reviews', 'resources', 'compare', 'schedule'],
  api: ['protocols', 'tokens', 'usage', 'models', 'playground', 'wallet'],
  store: ['gpt', 'codex', 'check', 'upgrade', 'progress', 'receipts'],
  platform: ['identity', 'apps', 'scopes', 'consent'],
}
const hosts = { api: 'newapi.stuhelper.com', store: 'store.stuhelper.org' }

Page(
  screen(
    'portal',
    (v) => {
      let product: keyof typeof products = 'campus'
      const host = () => (product === 'api' || product === 'store' ? hosts[product] : '')
      function project() {
        const title = {
          campus: t('portal.campus.name'),
          api: 'StuHelper API',
          store: 'StuHelper Store',
          platform: t('portal.platform.title'),
        }
        const tabs = {
          campus: t('nav.campus'),
          api: 'API',
          store: 'Store',
          platform: t('nav.platform'),
        }
        v.set({
          tools: v.query.section === 'tools' ? [
            ...homeServices(),
            ...(enabled('schedule') ? [{ value: 'schedule', name: t('schedule.title'), icon: 'calendarDays' }] : []),
            ...(enabled('search') ? [{ value: 'search', name: t('browse.popular'), icon: 'search' }] : []),
            ...(enabled('favorites') ? [{ value: 'favorites', name: t('browse.favorites'), icon: 'bookmark' }] : []),
            ...(has('community') ? [{ value: 'feed', name: t('community.title'), icon: 'messagesSquare' }] : []),
          ] : [],
          visits: v.query.section === 'tools' ? campusVisits(v.school) : [],
          product,
          tabs: Object.entries(tabs).map(([value, label]) => ({ value, label })),
          name: title[product],
          tag: t('portal.' + product + '.tag'),
          lead: t('portal.' + product + '.lead'),
          developer: enabled('developerApps'),
          site: host() ? 'https://' + host() : '',
          points: products[product].map((key) => ({
            key,
            title: t('portal.' + product + '.points.' + key + '.title'),
            text: t('portal.' + product + '.points.' + key + '.text'),
          })),
        })
      }
      return {
        load: project,
        project,
        selectProduct({ value }) {
          if (!Object.hasOwn(products, value)) return
          product = value as keyof typeof products
          project()
        },
        async copySite() {
          if (host()) await wx.setClipboardData({ data: 'https://' + host() })
        },
      }
    },
    { initial: () => ({ model: { tabs: [], points: [], site: '' } }) },
  ),
)
