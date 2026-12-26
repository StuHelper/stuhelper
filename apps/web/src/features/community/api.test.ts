import { expect, it } from 'vitest'
import { channels, channelLabel, linkedKinds, specs, type Meta } from './api'

it('keeps channel and link options scoped to the selected zone and school metadata', () => {
  const item = { channel: 'events', label_key: 'event.title', zone: 'mutual_aid', linked_kinds: ['event'] }
  const meta: Meta = {
    extension_channels: [item, item], posts_enabled: true, allow_anonymous: false, moderation_mode: 'pending',
  }
  expect(channels('', meta).filter((key) => key === 'events')).toHaveLength(1)
  expect(channels('square', meta)).not.toContain('events')
  expect(channels('mutual_aid', meta)).toContain('events')
  expect(channels('mutual_aid', null)).not.toContain('events')
  expect(channelLabel('events', specs(meta, 'mutual_aid'))).toBe(item.label_key)
  expect(linkedKinds(specs(meta, 'square'))).not.toContain('event')
  expect(linkedKinds(specs(meta, 'mutual_aid'))).toContain('event')
})
