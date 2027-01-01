import {
  Bell,
  Blocks,
  Bookmark,
  CalendarDays,
  Code2,
  KeyRound,
  MessagesSquare,
  FileText,
  FolderOpen,
  ThumbsUp,
  FileCheck2,
  LockKeyhole,
  MessageSquarePlus,
  UserRound,
  UserRoundCog,
} from 'lucide-vue-next'
import { useActiveSchool } from '../../shared/school'
import type { MeNavItem } from '@stuhelper/client-core'
import { computed, type Component } from 'vue'
import { routeAllowed, useCapabilities, useRuntime } from '@stuhelper/vue-core'

/**
 * Top-level personal-center destinations, listed once. The desktop side navigation shows
 * them in this order; phones have no side navigation, so the overview page shows the
 * same entries grouped like a settings menu. Child pages link from their parent.
 */
export interface MeLink {
  to:
    | '/me'
    | '/me/schedule'
    | '/me/notifications'
    | '/me/profile'
    | '/me/privacy'
    | '/me/account'
    | '/me/apps'
    | '/developers'
    | '/me/reviews'
    | '/me/votes'
    | '/me/resources'
    | '/me/posts'
    | '/me/favorites'
    | '/me/feedback'
  capability?:
    | 'catalog'
    | 'reviews'
    | 'resources'
    | 'favorites'
    | 'community'
    | 'notifications'
    | 'open_platform'
    | 'feedback'
  label: string
  icon: Component
  tile: string
  /** Section of the phone menu. The overview itself is the menu, so it has none. */
  group?: MeNavItem['group']
  /** Display order within its group. Lower numbers appear first. */
  order?: number
  /** One line under the title in the phone menu. */
  detail?: string
}

export const meLinks: MeLink[] = [
  { to: '/me', label: 'me.overview', icon: UserRound, tile: 'var(--c-gray)', order: 0 },
  {
    to: '/me/schedule',
    label: 'schedule.title',
    icon: CalendarDays,
    tile: 'var(--c-cyan)',
    group: 'content',
    order: 10,
    capability: 'catalog',
  },
  {
    to: '/me/notifications',
    label: 'notifications.title',
    icon: Bell,
    tile: 'var(--c-indigo)',
    group: 'content',
    order: 20,
    capability: 'notifications',
  },
  {
    to: '/me/reviews',
    label: 'me.reviews',
    icon: FileText,
    tile: 'var(--c-blue)',
    group: 'content',
    order: 30,
    capability: 'reviews',
  },
  {
    to: '/me/posts',
    label: 'community.mine',
    icon: MessagesSquare,
    tile: 'var(--c-green)',
    group: 'content',
    order: 40,
    capability: 'community',
  },
  {
    to: '/me/favorites',
    label: 'favorites.title',
    icon: Bookmark,
    tile: 'var(--c-orange)',
    group: 'content',
    order: 50,
    capability: 'favorites',
  },
  {
    to: '/me/resources',
    label: 'resources.mine',
    icon: FolderOpen,
    tile: 'var(--c-orange)',
    group: 'content',
    order: 60,
    capability: 'resources',
  },
  {
    to: '/me/votes',
    label: 'search.votes.title',
    icon: ThumbsUp,
    tile: 'var(--c-blue)',
    group: 'content',
    order: 70,
    capability: 'reviews',
  },
  {
    to: '/developers',
    label: 'openPlatform.developers.title',
    icon: Code2,
    tile: 'var(--c-green)',
    group: 'services',
    order: 50,
    capability: 'open_platform',
  },
  {
    to: '/me/profile',
    label: 'profile.title',
    icon: UserRoundCog,
    tile: 'var(--c-pink)',
    group: 'account',
    order: 10,
  },
  {
    to: '/me/account',
    label: 'security.title',
    icon: LockKeyhole,
    tile: 'var(--c-gray)',
    group: 'account',
    order: 30,
  },
  {
    to: '/me/privacy',
    label: 'privacy.title',
    icon: FileCheck2,
    tile: 'var(--c-indigo)',
    group: 'account',
    order: 40,
    detail: 'me.links.privacy',
  },
  {
    to: '/me/apps',
    label: 'openPlatform.authorizedApps.title',
    icon: KeyRound,
    tile: 'var(--c-blue)',
    group: 'account',
    order: 50,
    capability: 'open_platform',
  },
  {
    to: '/me/feedback',
    label: 'me.helpFeedback',
    icon: MessageSquarePlus,
    tile: 'var(--c-orange)',
    group: 'account',
    order: 90,
    capability: 'feedback',
  },
]

/** Phone menu sections in display order, with the message key of each heading. */
export const meGroups = [
  { id: 'content', title: 'me.content' },
  { id: 'services', title: 'me.groups.services' },
  { id: 'account', title: 'me.groups.account' },
] as const

// Both menus use the same destinations and route access decisions.
export function useMeLinks(memberPage = true) {
  const { extensions, routes, principal } = useRuntime()
  // Public capture and callback pages must never start an authenticated profile request.
  const school = memberPage && routes.some(r => r.path === '/me/schedule')
    ? useActiveSchool().school
    : undefined
  const { has, data } = useCapabilities()
  const extra = extensions.flatMap((ext) => ext.meNavItems ?? []).map((item) => ({
    ...item,
    icon: item.icon ?? Blocks,
    tile: item.tile ?? 'var(--c-blue)',
    group: item.group ?? 'account',
  }))
  return computed(() =>
    [...meLinks, ...extra]
      .filter((link) => {
        if (link.to === '/me/schedule' && !school?.value?.my_schedule_enabled) return false
        if (link.capability && !has(link.capability)) return false
        const route = routes.find(({ path }) => path === link.to)
        return !route || routeAllowed(route.meta, principal.value, data.value?.enabled ?? [])
      })
      .sort((a, b) => (a.order ?? 100) - (b.order ?? 100)),
  )
}

export function useMeDestination() {
  const { school, routes } = useRuntime()
  return (path: string) => school.value && routes.find((r) => r.path === path)?.meta.preserveSchool
    ? { path, query: { school: school.value } }
    : path
}
