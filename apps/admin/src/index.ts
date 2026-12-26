import { reviewModeration } from './features/academic/reviewModeration'
import { directModeration } from './features/moderation/api'
import { createShell, type AppOptions } from '@stuhelper/vue-core'
import messages from '@stuhelper/i18n/admin'
import App from './App.vue'
import './styles/theme.css'
export { default as AdminPage } from './shared/ui/AdminPage.vue'
export { default as LoadState } from './shared/ui/LoadState.vue'

export function createAdminApp(options: AppOptions = {}) {
  return createShell(
    App,
    [
      {
        path: '/',
        component: () => import('./features/overview/OverviewView.vue'),
        meta: {
          title: 'overview.title',
          permission: 'admin.overview.read',
          menu: true,
          capability: 'overview',
        },
      },
      {
        path: '/policies',
        component: () => import('./features/policies/PolicyCenterView.vue'),
        meta: {
          title: 'policies.title',
          permission: 'platform.policies.read',
          menu: true,
          capability: 'policies',
        },
      },
      {
        path: '/users',
        component: () => import('./features/users/UsersView.vue'),
        meta: {
          title: 'users.title',
          permission: 'users.read',
          globalScope: true,
          menu: true,
        },
      },
      {
        path: '/closures',
        component: () => import('./features/users/ClosuresView.vue'),
        meta: {
          title: 'closures.title',
          permission: 'users.read',
          globalScope: true,
          menu: true,
        },
      },
      {
        path: '/profile-screening',
        component: () => import('./features/users/ProfileScreeningView.vue'),
        meta: {
          title: 'profileScreening.title',
          permission: 'profiles.screening.manage',
          globalScope: true,
          menu: true,
        },
      },
      {
        path: '/legal',
        component: () => import('./features/legal/LegalView.vue'),
        meta: {
          title: 'legal.title',
          permission: 'legal.manage',
          globalScope: true,
          menu: true,
          capability: 'legal',
        },
      },
      {
        path: '/feedback',
        component: () => import('./features/feedback/FeedbackView.vue'),
        meta: {
          title: 'feedback.title',
          permission: 'feedback.read',
          globalScope: true,
          menu: true,
          capability: 'feedback',
        },
      },
      {
        path: '/wiki',
        component: () => import('./features/wiki/Manage.vue'),
        meta: { title: 'wiki.title', permission: 'wiki.moderate', menu: true, capability: 'wiki' },
      },
      {
        path: '/wiki/sections',
        component: () => import('./features/wiki/SectionsView.vue'),
        meta: { title: 'wiki.sections', permission: 'wiki.manage', menu: true, capability: 'wiki' },
      },
      {
        path: '/wiki/delegations',
        component: () => import('./features/wiki/DelegationsView.vue'),
        meta: { title: 'wiki.delegationsTitle', permission: 'wiki.delegate', menu: true, capability: 'wiki' },
      },
      {
        path: '/community',
        component: () => import('./features/community/Manage.vue'),
        meta: {
          title: 'community.title',
          permission: 'community.moderate',
          menu: true,
          capability: 'community',
        },
      },
      {
        path: '/groups',
        component: () => import('./features/groups/Manage.vue'),
        meta: {
          title: 'groups.title',
          permission: 'groups.moderate',
          menu: true,
          capability: 'groups',
        },
      },
      {
        path: '/open-platform',
        component: () => import('./features/openplatform/Manage.vue'),
        meta: {
          title: 'openPlatform.title',
          permission: 'open_platform.manage',
          menu: true,
          capability: 'open_platform',
        },
      },
      {
        path: '/resources',
        component: () => import('./features/resources/Manage.vue'),
        meta: {
          title: 'resources.title',
          permission: 'resources.moderate',
          menu: true,
          capability: 'resources',
        },
      },
      {
        path: '/resources/categories',
        component: () => import('./features/resources/Taxonomy.vue'),
        meta: {
          title: 'resources.categories',
          permission: 'resources.manage',
          menu: true,
          capability: 'resources',
        },
      },
      {
        path: '/resources/directories',
        component: () => import('./features/resources/Taxonomy.vue'),
        meta: {
          title: 'resources.directories',
          permission: 'resources.manage',
          menu: true,
          capability: 'resources',
        },
      },
      {
        path: '/storage',
        component: () => import('./features/resources/Storage.vue'),
        meta: {
          title: 'resources.storage',
          permission: 'storage.read',
          menu: true,
          capability: 'storage',
        },
      },
      {
        path: '/schools',
        component: () => import('./features/academic/SchoolsView.vue'),
        meta: {
          title: 'catalog.schools',
          permission: 'catalog.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/catalog',
        component: () => import('./features/academic/CatalogView.vue'),
        meta: {
          title: 'catalog.catalog',
          permission: 'catalog.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/catalog/timetables',
        component: () => import('./features/academic/TimetableView.vue'),
        meta: {
          title: 'page.timetable.title',
          permission: 'catalog.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/teacher-homepage',
        component: () => import('./features/academic/TeacherHomepageView.vue'),
        meta: {
          title: 'page.teacherHomepage.title',
          permission: 'teacher_homepage.read',
          menu: true,
          capability: 'catalog',
        },
      },
      {
        path: '/teacher-homepage/matching',
        component: () => import('./features/academic/TeacherHomepageView.vue'),
        meta: {
          title: 'page.teacherHomepage.matchingTitle',
          permission: 'teacher_homepage.read',
          capability: 'catalog',
        },
      },
      {
        path: '/moderation/triage',
        component: () => import('./features/moderation/TriageView.vue'),
        meta: {
          title: 'page.moderation.triageTitle',
          permission: 'moderation.decide',
          capability: 'moderation',
          menu: true,
        },
      },
      {
        path: '/moderation/queue',
        component: () => import('./features/moderation/ModerationWorkbench.vue'),
        meta: {
          title: 'page.moderation.queueTitle',
          permission: 'moderation.decide',
          capability: 'moderation',
          menu: true,
        },
      },
      {
        path: '/moderation/content',
        component: () => import('./features/moderation/ModerationView.vue'),
        meta: {
          title: 'page.moderation.contentTitle',
          permission: reviewModeration.permission,
          capability: 'moderation',
          menu: true,
        },
      },
      {
        path: '/roles',
        component: () => import('./features/access/RolesView.vue'),
        meta: { title: 'roles.title', permission: 'platform.roles.read', menu: true },
      },
      {
        path: '/bindings',
        component: () => import('./features/access/BindingsView.vue'),
        meta: { title: 'bindings.title', permission: 'platform.bindings.read', menu: true },
      },
      {
        path: '/audit',
        component: () => import('./features/access/AuditView.vue'),
        meta: {
          title: 'audit.title',
          permission: 'platform.audit.read',
          menu: true,
          capability: 'audit',
        },
      },
    ],
    messages,
    options,
  ).provide(directModeration, reviewModeration)
}
