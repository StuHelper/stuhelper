import { launch, resume } from './runtime/boot'
let initial = true
App({
  onLaunch: launch,
  onShow() {
    if (!initial) resume()
    initial = false
  },
})
