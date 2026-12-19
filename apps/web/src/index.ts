import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import App from './App.vue'
import Campus from './Campus.vue'
import Home from './Home.vue'
import ProductView from './ProductView.vue'
import Profile from './Profile.vue'
import PublicProfile from './PublicProfile.vue'
import '@stuhelper/design-tokens/tokens.css'
import './style.css'
import './shell.css'
import './landing.css'
import './account.css'

export function createWebApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      { path: '/', component: Home, meta: { title: 'common.home', menu: true } },
      { path: '/campus', component: Campus, meta: { title: 'nav.campus' } },
      {
        path: '/newapi',
        component: ProductView,
        meta: { title: 'nav.products' },
      },
      {
        path: '/store',
        component: ProductView,
        meta: { title: 'nav.products' },
      },
      {
        path: '/profile',
        component: Profile,
        meta: { title: 'profile.title', menu: true, member: true },
      },
      { path: '/@:username', component: PublicProfile, meta: { title: 'profile.public' } },
    ],
    messages,
    options,
  )
}
