import { FileCheck2, LockKeyhole, UserRound, UserRoundCog } from 'lucide-vue-next'
import type { Component } from 'vue'

/**
 * Every page of the personal center, listed once. The desktop side navigation shows
 * them in this order; phones have no side navigation, so the overview page shows the
 * same entries grouped like a settings menu. A page missing here is unreachable on phones.
 */
export interface MeLink {
  to: '/me' | '/me/profile' | '/me/privacy' | '/me/account'
  label: string
  icon: Component
  tile: string
  /** Section of the phone menu. The overview itself is the menu, so it has none. */
  group?: 'account'
  /** One line under the title in the phone menu. */
  detail?: string
}

export const meLinks: MeLink[] = [
  { to: '/me', label: 'me.overview', icon: UserRound, tile: 'var(--c-gray)' },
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
]

/** Phone menu sections in display order, with the message key of each heading. */
export const meGroups = [{ id: 'account', title: 'me.groups.account' }] as const
