import {
  Bell,
  Blocks,
  Bookmark,
  CalendarDays,
  Code2,
  KeyRound,
  MessagesSquare,
  FileText,
  ThumbsUp,
  FileCheck2,
  LockKeyhole,
  MessageSquarePlus,
  UserRound,
  UserRoundCog,
} from 'lucide-vue-next'
import { computed, type Component } from 'vue'
import { routeAllowed, useCapabilities, useRuntime } from '@stuhelper/vue-core'

/**
 * Every page of the personal center, listed once. The desktop side navigation shows
 * them in this order; phones have no side navigation, so the overview page shows the
 * same entries grouped like a settings menu. A page missing here is unreachable on phones.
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
  group?: 'account' | 'content'
  /** One line under the title in the phone menu. */
  detail?: string
}

export const meLinks: MeLink[] = [
  { to: '/me', label: 'me.overview', icon: UserRound, tile: 'var(--c-gray)' },
  {
    to: '/me/schedule',
    label: 'schedule.title',
    icon: CalendarDays,
    tile: 'var(--c-cyan)',
    group: 'content',
    capability: 'catalog',
  },
  {
    to: '/me/notifications',
    label: 'notifications.title',
    icon: Bell,
    tile: 'var(--c-indigo)',
    group: 'content',
    capability: 'notifications',
  },
  {
    to: '/me/reviews',
    label: 'me.reviews',
    icon: FileText,
    tile: 'var(--c-blue)',
    group: 'content',
    capability: 'reviews',
  },
  {
    to: '/me/posts',
    label: 'community.mine',
    icon: MessagesSquare,
    tile: 'var(--c-green)',
    group: 'content',
    capability: 'community',
  },
  {
    to: '/me/favorites',
    label: 'favorites.title',
    icon: Bookmark,
    tile: 'var(--c-orange)',
    group: 'content',
    capability: 'favorites',
  },
  {
    to: '/me/resources',
    label: 'resources.mine',
    icon: FileText,
    tile: 'var(--c-blue)',
    group: 'content',
    capability: 'resources',
  },
  {
    to: '/me/votes',
    label: 'search.votes.title',
    icon: ThumbsUp,
    tile: 'var(--c-blue)',
    group: 'content',
    capability: 'reviews',
  },
  {
    to: '/me/profile',
    label: 'profile.title',
    icon: UserRoundCog,
    tile: 'var(--c-pink)',
    group: 'account',
  },
  {
    to: '/me/account',
    label: 'security.title',
    icon: LockKeyhole,
    tile: 'var(--c-gray)',
    group: 'account',
  },
  {
    to: '/me/privacy',
    label: 'privacy.title',
    icon: FileCheck2,
    tile: 'var(--c-indigo)',
    group: 'account',
    detail: 'me.links.privacy',
  },
  {
    to: '/me/apps',
    label: 'openPlatform.authorizedApps.title',
    icon: KeyRound,
    tile: 'var(--c-blue)',
    group: 'account',
    capability: 'open_platform',
  },
  {
    to: '/developers',
    label: 'openPlatform.developers.title',
    icon: Code2,
    tile: 'var(--c-green)',
    group: 'account',
    capability: 'open_platform',
  },
  {
    to: '/me/feedback',
    label: 'feedback.title',
    icon: MessageSquarePlus,
    tile: 'var(--c-orange)',
    group: 'account',
    capability: 'feedback',
  },
]

/** Phone menu sections in display order, with the message key of each heading. */
export const meGroups = [
  { id: 'content', title: 'me.content' },
  { id: 'account', title: 'me.groups.account' },
] as const

// Both menus use the same destinations and route access decisions.
export function useMeLinks() {
  const { extensions, routes, principal } = useRuntime()
  const { has, data } = useCapabilities()
  const extra = extensions.flatMap((ext) => ext.meNavItems ?? []).map((item) => ({
    ...item,
    icon: item.icon ?? Blocks,
    tile: item.tile ?? 'var(--c-blue)',
    group: item.group ?? 'account',
  }))
  return computed(() =>
    [...meLinks, ...extra].filter((link) => {
      if (link.capability && !has(link.capability)) return false
      const route = routes.find(({ path }) => path === link.to)
      return !route || routeAllowed(route.meta, principal.value, data.value?.enabled ?? [])
    }),
  )
}
