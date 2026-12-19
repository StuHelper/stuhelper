import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import App from './App.vue'
import { BookOpen, Compass, GraduationCap, Search, UserRound } from 'lucide-vue-next'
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
import './catalog.css'

export function createWebApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      {
        path: '/',
        component: Home,
        meta: { title: 'common.home', menu: true, product: 'portal', platform: '#platform' },
      },
      {
        path: '/campus',
        component: Campus,
        meta: {
          title: 'nav.campus',
          product: 'campus',
          menu: true,
          tab: 'catalog.discover',
          icon: Compass,
        },
      },
      {
        path: '/newapi',
        component: ProductView,
        meta: { title: 'nav.products', product: 'api', menu: true },
      },
      {
        path: '/store',
        component: ProductView,
        meta: { title: 'nav.products', product: 'store', menu: true },
      },
      {
        path: '/courses',
        component: () => import('./Directory.vue'),
        meta: {
          title: 'catalog.courses',
          member: true,
          menu: true,
          capability: 'catalog',
          tab: 'catalog.courses',
          shortcut: 'catalog.directory',
          icon: BookOpen,
          kind: 'course',
        },
      },
      {
        path: '/courses/:short_code',
        component: () => import('./Subject.vue'),
        meta: {
          title: 'catalog.course',
          member: true,
          capability: 'catalog',
          kind: 'course',
          parent: '/courses',
        },
      },
      {
        path: '/teachers',
        component: () => import('./Directory.vue'),
        meta: {
          title: 'catalog.teachers',
          member: true,
          menu: true,
          capability: 'catalog',
          tab: 'catalog.teachers',
          shortcut: 'catalog.people',
          icon: GraduationCap,
          kind: 'teacher',
        },
      },
      {
        path: '/teachers/:short_code',
        component: () => import('./Subject.vue'),
        meta: {
          title: 'catalog.teacher',
          member: true,
          capability: 'catalog',
          kind: 'teacher',
          parent: '/teachers',
        },
      },
      {
        path: '/search',
        component: () => import('./Search.vue'),
        meta: {
          title: 'catalog.submit',
          member: true,
          menu: true,
          capability: 'search',
          tab: 'catalog.submit',
          shortcut: 'catalog.global',
          icon: Search,
          mobileOnly: true,
        },
      },
      {
        path: '/profile',
        component: Profile,
        meta: {
          title: 'profile.title',
          product: 'account',
          menu: true,
          member: true,
          tab: 'nav.me',
          shortcut: 'profile.title',
          icon: UserRound,
          mobileOnly: true,
        },
      },
      {
        path: '/@:username',
        component: PublicProfile,
        meta: { title: 'profile.public', product: 'public' },
      },
    ],
    messages,
    options,
  )
}
