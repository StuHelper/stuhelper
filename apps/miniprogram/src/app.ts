import { launch, resume } from './runtime/boot'
import { clearViews } from './runtime/session'
let initial = true
App({
  onLaunch() {
    launch()
  },
  onShow() {
    if (!initial) resume()
    initial = false
  },
  onHide() {
    clearViews('background')
  },
})
