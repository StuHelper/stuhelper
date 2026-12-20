import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/user'
import { BookOpen, Compass, GraduationCap, Search, UserRound } from 'lucide-vue-next'
import App from './App.vue'
import PortalView from './features/portal/PortalView.vue'
import ProductView from './features/portal/ProductView.vue'
import HomeView from './features/home/HomeView.vue'
import NotFoundView from './features/home/NotFoundView.vue'
import { meLinks } from './features/account/links'
import './styles/base.css'
import './styles/components.css'
import './styles/browse.css'

const directory = () => import('./features/academic/DirectoryView.vue')
const subject = () => import('./features/academic/SubjectView.vue')
const personal = {
  '/me/resources': () => import('./features/resources/Mine.vue'),
  '/me/reviews': () => import('./features/academic/MyReviewsView.vue'),
  '/me/votes': () => import('./features/search/MyVotesView.vue'),
  '/me': () => import('./features/account/OverviewView.vue'),
  '/me/profile': () => import('./features/account/ProfileView.vue'),
  '/me/privacy': () => import('./features/account/PrivacyView.vue'),
  '/me/account': () => import('./features/account/SecurityView.vue'),
}

export function createWebApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      {
        path: '/',
        component: PortalView,
        meta: { title: 'brand.title', section: 'portal', platform: '#platform' },
      },
      {
        path: '/newapi',
        component: ProductView,
        meta: { title: 'nav.products', section: 'api', menu: true },
      },
      {
        path: '/store',
        component: ProductView,
        meta: { title: 'nav.products', section: 'store', menu: true },
      },
      {
        path: '/campus',
        component: HomeView,
        meta: {
          title: 'nav.campus',
          section: 'home',
          menu: true,
          tab: 'nav.discover',
          icon: Compass,
        },
      },
      {
        path: '/courses',
        component: directory,
        meta: {
          title: 'nav.courses',
          section: 'courses',
          kind: 'course',
          member: true,
          capability: 'catalog',
          menu: true,
          tab: 'nav.courses',
          shortcut: 'catalog.directory',
          icon: BookOpen,
        },
      },
      {
        path: '/courses/:code([1-9]\\d{9})',
        component: subject,
        meta: {
          title: 'academic.course',
          section: 'courses',
          kind: 'course',
          member: true,
          capability: 'catalog',
        },
      },
      {
        path: '/teachers',
        component: directory,
        meta: {
          title: 'nav.teachers',
          section: 'teachers',
          kind: 'teacher',
          member: true,
          capability: 'catalog',
          menu: true,
          tab: 'nav.teachers',
          shortcut: 'catalog.people',
          icon: GraduationCap,
        },
      },
      {
        path: '/teachers/:code([1-9]\\d{9})',
        component: subject,
        meta: {
          title: 'academic.teacher',
          section: 'teachers',
          kind: 'teacher',
          member: true,
          capability: 'catalog',
        },
      },
      {
        path: '/resources',
        component: () => import('./features/resources/Browse.vue'),
        meta: {
          title: 'resources.title',
          section: 'courses',
          menu: true,
          member: true,
          capability: 'resources',
          icon: BookOpen,
        },
      },
      {
        path: '/resources/new',
        component: () => import('./features/resources/Editor.vue'),
        meta: { title: 'resources.new', section: 'courses', member: true, capability: 'resources' },
      },
      {
        path: '/resources/:code/edit',
        component: () => import('./features/resources/Editor.vue'),
        meta: {
          title: 'resources.edit',
          section: 'courses',
          member: true,
          capability: 'resources',
        },
      },
      {
        path: '/resources/:code',
        component: () => import('./features/resources/Detail.vue'),
        meta: {
          title: 'resources.title',
          section: 'courses',
          member: true,
          capability: 'resources',
        },
      },
      {
        path: '/search',
        component: () => import('./features/search/SearchView.vue'),
        meta: {
          title: 'search.title',
          section: 'search',
          member: true,
          capability: 'search',
          menu: true,
          tab: 'search.title',
          shortcut: 'catalog.global',
          icon: Search,
          mobileOnly: true,
        },
      },
      {
        path: '/reviews/:code([1-9][0-9]{9})',
        component: () => import('./features/academic/ReviewLinkView.vue'),
        meta: { title: 'browse.reviews', section: 'courses', member: true, capability: 'reviews' },
      },
      {
        path: '/me/reviews/:id',
        component: () => import('./features/academic/OwnEntryView.vue'),
        meta: { title: 'me.ownEntry', section: 'me', member: true, capability: 'reviews' },
      },
      ...meLinks.map((link) => ({
        path: link.to,
        component: personal[link.to],
        meta: {
          title: link.label,
          capability: link.capability,
          section: 'me',
          member: true,
          menu: true,
          mobileOnly: true,
          icon: UserRound,
          ...(link.to === '/me' ? { tab: 'nav.me', shortcut: 'me.title' } : {}),
        },
      })),
      {
        path: '/@:username',
        component: () => import('./features/account/PublicProfileView.vue'),
        meta: { title: 'profile.public', section: 'public' },
      },
      {
        path: '/:pathMatch(.*)*',
        component: NotFoundView,
        meta: { title: 'notFound.title', section: 'missing' },
      },
    ],
    messages,
    options,
  )
}
