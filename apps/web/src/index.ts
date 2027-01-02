import { createShell, type AppOptions } from '@stuhelper/vue-core'
import type { ProfileSectionSlot } from '@stuhelper/client-core'
import messages from '@stuhelper/i18n/user'
import {
  LibraryBig,
  MessagesSquare,
  BookOpen,
  Compass,
  Flame,
  FolderOpen,
  GraduationCap,
  Scale,
  UserRound,
  Users,
} from 'lucide-vue-next'
import App from './App.vue'
import { createPageScroll } from './app/transition'
import HomeView from './features/home/HomeView.vue'
import NotFoundView from './features/home/NotFoundView.vue'
import { meLinks } from './features/account/links'
import './styles/base.css'
import './styles/components.css'
import './styles/browse.css'

// Optional web contributions live inside the signed-in overview, separate from public profiles.
declare module '@stuhelper/client-core' {
  interface RouteMeta {
    bottomTab?: boolean
    homeShortcut?: boolean | 'mobile'
  }
  interface ClientExtension {
    meOverviewSections?: ProfileSectionSlot[]
    /** Paths of accessible meNavItems to promote below the profile. */
    'me.shortcuts'?: string[]
  }
}

const PortalView = () => import('./features/portal/PortalView.vue')
const ProductView = () => import('./features/portal/ProductView.vue')
const directory = () => import('./features/academic/DirectoryView.vue')
const subject = () => import('./features/academic/SubjectView.vue')
const personal = {
  '/me/schedule': () => import('./features/academic/ScheduleView.vue'),
  '/me/notifications': () => import('./features/notifications/NotificationsView.vue'),
  '/me/favorites': () => import('./features/favorites/FavoritesView.vue'),
  '/me/posts': () => import('./features/community/MyPostsView.vue'),
  '/me/resources': () => import('./features/resources/Mine.vue'),
  '/me/reviews': () => import('./features/academic/MyReviewsView.vue'),
  '/me/votes': () => import('./features/search/MyVotesView.vue'),
  '/me': () => import('./features/account/OverviewView.vue'),
  '/me/profile': () => import('./features/account/ProfileView.vue'),
  '/me/privacy': () => import('./features/account/PrivacyView.vue'),
  '/me/account': () => import('./features/account/SecurityView.vue'),
  '/me/apps': () => import('./features/openplatform/AuthorizedAppsView.vue'),
  '/developers': () => import('./features/openplatform/DeveloperAppsView.vue'),
  '/me/feedback': () => import('./features/feedback/FeedbackView.vue'),
}

const redirects = [
  ['/me/courses', '/me'],
  ['/offerings/:id', '/courses'],
  ['/classes/:id', '/courses'],
  ['/me/developer', '/developers'],

].map(([path, redirect]) => ({ path, redirect, component: NotFoundView, meta: { title: 'brand.title' } }))

const communityRedirect = {
  path: '/community/boya/:id',
  redirect: (to: { params: { id: string }; query: Record<string, unknown> }) => ({
    path: '/boya/' + encodeURIComponent(to.params.id), query: to.query,
  }),
  component: NotFoundView,
  meta: { title: 'brand.title' },
}

export function createWebApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      ...redirects,
      communityRedirect,
      {
        path: '/popular',
        component: () => import('./features/search/SearchView.vue'),
        meta: { title: 'search.popular.title', section: 'search', product: 'home', member: true,
          capability: 'search', preserveSchool: true, icon: Flame },
      },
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
          product: 'home',
          menu: true,
          tab: 'nav.discover',
          bottomTab: true,
          icon: Compass,
        },
      },
      {
        path: '/courses',
        component: directory,
        meta: {
          title: 'nav.courses',
          section: 'courses',
          product: 'home',
          kind: 'course',
          member: true,
          capability: 'catalog',
          menu: true,
          tab: 'nav.courses',
          bottomTab: true,
          icon: BookOpen,
        },
      },
      {
        path: '/courses/:code([1-9]\\d{9})',
        component: subject,
        meta: {
          title: 'academic.course',
          hasLocalComposeAction: true,
          protectedContent: true,
          section: 'courses',
          product: 'home',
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
          product: 'home',
          kind: 'teacher',
          member: true,
          capability: 'catalog',
          menu: true,
          tab: 'nav.teachers',
          bottomTab: true,
          icon: GraduationCap,
        },
      },
      {
        path: '/teachers/:code([1-9]\\d{9})',
        component: subject,
        meta: {
          title: 'academic.teacher',
          hasLocalComposeAction: true,
          protectedContent: true,
          section: 'teachers',
          product: 'home',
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
          section: 'resources',
          product: 'home',
          menu: true,
          tab: 'browse.resourcesShort',
          bottomTab: true,
          member: true,
          capability: 'resources',
          icon: FolderOpen,
        },
      },
      {
        path: '/resources/new',
        component: () => import('./features/resources/Editor.vue'),
        meta: {
          title: 'resources.new',
          section: 'resources',
          product: 'home',
          member: true,
          capability: 'resources',
        },
      },
      {
        path: '/resources/:code/edit',
        component: () => import('./features/resources/Editor.vue'),
        meta: {
          title: 'resources.edit',
          section: 'resources',
          product: 'home',
          member: true,
          capability: 'resources',
        },
      },
      {
        path: '/resources/:code',
        component: () => import('./features/resources/Detail.vue'),
        meta: {
          title: 'resources.title',
          section: 'resources',
          product: 'home',
          protectedContent: true,
          member: true,
          capability: 'resources',
        },
      },
      {
        path: '/wiki',
        component: () => import('./features/wiki/WikiIndex.vue'),
        meta: {
          title: 'wiki.title',
          section: 'wiki',
          product: 'home',
          member: true,
          capability: 'wiki',
          menu: true,
          tab: 'wiki.title',
          shortcut: 'wiki.title',
          homeShortcut: 'mobile',
          desktopOnly: true,
          preserveSchool: true,
          icon: LibraryBig,
        },
      },
      {
        path: '/schools/:school([a-z0-9][a-z0-9-]{1,47})/wiki',
        component: () => import('./features/wiki/WikiHomeView.vue'),
        meta: { title: 'wiki.title', section: 'wiki', member: true, capability: 'wiki' },
      },
      {
        path: '/schools/:school([a-z0-9][a-z0-9-]{1,47})/wiki/new',
        component: () => import('./features/wiki/WikiEditorView.vue'),
        meta: { title: 'wiki.new', section: 'wiki', member: true, capability: 'wiki' },
      },
      {
        path: '/schools/:school([a-z0-9][a-z0-9-]{1,47})/wiki/p/:code([1-9]\\d{9})/edit',
        component: () => import('./features/wiki/WikiEditorView.vue'),
        meta: { title: 'wiki.edit', section: 'wiki', member: true, capability: 'wiki' },
      },
      {
        path: '/schools/:school([a-z0-9][a-z0-9-]{1,47})/wiki/p/:code([1-9]\\d{9})/history',
        component: () => import('./features/wiki/WikiHistoryView.vue'),
        meta: { title: 'wiki.history', section: 'wiki', member: true, capability: 'wiki' },
      },
      {
        path: '/schools/:school([a-z0-9][a-z0-9-]{1,47})/wiki/p/:code([1-9]\\d{9})/:slug?',
        component: () => import('./features/wiki/WikiPageView.vue'),
        meta: { title: 'wiki.title', section: 'wiki', member: true, capability: 'wiki' },
      },
      {
        path: '/community',
        component: () => import('./features/community/CommunityView.vue'),
        meta: {
          title: 'community.title',
          hasLocalComposeAction: true,
          tab: 'community.title',
          shortcut: 'community.title',
          homeShortcut: 'mobile',
          section: 'community',
          product: 'home',
          member: true,
          menu: true,
          desktopOnly: true,
          capability: 'community',
          icon: MessagesSquare,
        },
      },
      {
        path: '/community/posts/:code([1-9]\\d{9})',
        component: () => import('./features/community/CommunityPostView.vue'),
        meta: {
          title: 'community.title',
          section: 'community',
          product: 'home',
          member: true,
          capability: 'community',
        },
      },
      {
        path: '/groups',
        component: () => import('./features/groups/GroupsView.vue'),
        meta: {
          title: 'groups.title',
          tab: 'groups.title',
          shortcut: 'groups.title',
          homeShortcut: 'mobile',
          section: 'groups',
          product: 'home',
          member: true,
          menu: true,
          desktopOnly: true,
          capability: 'groups',
          icon: Users,
        },
      },
      {
        path: '/groups/:code([1-9]\\d{9})',
        component: () => import('./features/groups/GroupDetailView.vue'),
        meta: {
          title: 'groups.title',
          section: 'groups',
          product: 'home',
          member: true,
          capability: 'groups',
        },
      },
      {
        path: '/search',
        component: () => import('./features/search/SearchView.vue'),
        meta: {
          title: 'search.title',
          section: 'search',
          product: 'home',
          member: true,
          capability: 'search',
          menu: true,
          shortcut: 'browse.popular',
          homeShortcut: true,
          preserveSchool: true,
          icon: Flame,
        },
      },
      {
        path: '/reviews/:code([1-9][0-9]{9})',
        component: () => import('./features/academic/ReviewLinkView.vue'),
        meta: {
          title: 'browse.reviews',
          section: 'courses',
          product: 'home',
          member: true,
          capability: 'reviews',
          protectedContent: true,
        },
      },
      {
        path: '/me/reviews/:id',
        component: () => import('./features/academic/OwnEntryView.vue'),
        meta: { title: 'me.ownEntry', section: 'me', member: true, capability: 'reviews' },
      },
      {
        path: '/me/teacher-homepage/:code([1-9]\\d{9})',
        component: () => import('./features/academic/TeacherHomepageManageView.vue'),
        meta: {
          title: 'teacherHomepage.manageTitle',
          section: 'me',
          member: true,
          capability: 'catalog',
        },
      },
      ...meLinks.map((link) => ({
        path: link.to,
        component: personal[link.to],
        meta: {
          title: link.label,
          preserveSchool: true,
          capability: link.capability,
          section: 'me',
          member: true,
          menu: true,
          mobileOnly: true,
          icon: link.to === '/me' ? UserRound : link.icon,
          ...(link.to === '/me/favorites' ? { shortcut: 'browse.favorites', homeShortcut: true } : {}),
          ...(link.to === '/me' ? { tab: 'nav.me', bottomTab: true } : {}),
        },
      })),
      {
        path: '/oauth/authorize',
        component: () => import('./features/openplatform/OAuthAuthorizeView.vue'),
        meta: {
          title: 'openPlatform.authorize.title',
          section: 'open_platform',
          member: true,
          capability: 'open_platform',
        },
      },
      {
        path: '/compare',
        component: () => import('./features/compare/CompareView.vue'),
        meta: {
          title: 'compare.title',
          section: 'courses',
          product: 'home',
          member: true,
          capability: 'catalog',
          menu: true,
          desktopOnly: true,
          icon: Scale,
        },
      },
      {
        path: '/legal/:slug',
        component: () => import('./features/legal/LegalDocumentView.vue'),
        meta: { title: 'legal.title', section: 'legal', capability: 'legal' },
      },
      {
        path: '/legal/:slug/versions',
        component: () => import('./features/legal/LegalVersionsView.vue'),
        meta: { title: 'legal.historyTitle', section: 'legal', capability: 'legal' },
      },
      {
        path: '/legal/:slug/versions/:version',
        component: () => import('./features/legal/LegalDocumentView.vue'),
        meta: { title: 'legal.title', section: 'legal', capability: 'legal' },
      },
      {
        path: '/@:username',
        component: () => import('./features/account/PublicProfileView.vue'),
        meta: { title: 'profile.public', section: 'public' },
      },
      ...['/courses/id/:address', '/teachers/id/:address', '/courses/:address', '/teachers/:address', '/resources/items/:address', '/profiles/:address'].map((path) => ({
        path,
        component: () => import('./features/academic/AddressView.vue'),
        meta: {
          title: 'brand.title',
          member: !path.startsWith('/profiles/'),
          protectedContent: !path.startsWith('/profiles/'),
          ...(path.startsWith('/resources/') ? { capability: 'resources' } : path.startsWith('/profiles/') ? {} : { capability: 'catalog' }),
        },
      })),
      {
        path: '/:pathMatch(.*)*',
        component: NotFoundView,
        meta: { title: 'notFound.title', section: 'missing' },
      },
    ],
    messages,
    { scrollBehavior: createPageScroll(), ...options },
  )
}
