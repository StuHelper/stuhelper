import { screen } from '../../runtime/page'
import { readPublicProfile } from './profile.shared'

Page(
  screen('publicProfile', (v) => {
    const { username } = v.query
    return {
      async load() {
        v.set({ displayName: '', avatar: '' })
        v.set(await readPublicProfile(username, v.signal))
      },
      avatarFailed() {
        v.set({ avatar: '' })
      },
    }
  }),
)
