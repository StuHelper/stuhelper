// WeChat JSCore provides neither the Fetch value types used by openapi-fetch
// nor DOM globals. Only createWechatTransport actually sends requests.
import 'core-js/actual/url'
import 'core-js/actual/url-search-params'
import 'core-js/actual/dom-exception'
import 'core-js/actual/object/has-own'
import 'fast-text-encoding'
import './abort-support'
import 'abortcontroller-polyfill/dist/abortcontroller-polyfill-only'
import 'whatwg-fetch'

Reflect.deleteProperty(globalThis, '__FORCE_INSTALL_ABORTCONTROLLER_POLYFILL')

// openapi-fetch uses instanceof for every body, even on JSON-only calls.
// Multipart is deliberately unavailable: all binary writes use HttpClient.upload.
if (typeof FormData === 'undefined') {
  Object.defineProperty(globalThis, 'FormData', {
    value: class {
      constructor() {
        throw new TypeError('Multipart is not supported')
      }
    },
  })
}
