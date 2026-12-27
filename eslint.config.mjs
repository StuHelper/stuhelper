import ts from 'typescript-eslint'
import vue from 'eslint-plugin-vue'
const restrictedImports = [
  {
    name: 'axios',
    message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of axios.',
  },
  {
    name: 'openapi-fetch',
    message: 'Use @stuhelper/client-core instead of instantiating openapi-fetch directly.',
  },
  {
    name: '@tanstack/vue-query',
    importNames: ['useQuery', 'useMutation', 'useInfiniteQuery'],
    message: 'Use useScopedQuery / useScopedMutation from @stuhelper/vue-core.',
  },
]
const browserGlobals = ['window', 'globalThis', 'self']
const restrictedHTTP = browserGlobals.flatMap((object) =>
  ['fetch', 'XMLHttpRequest'].map((property) => ({
    object,
    property,
    message: 'Use the shared StuHelper HTTP client.',
  })),
)
// Script rules do not inspect Vue template expressions.
function templateProperty(properties, message) {
  const member = `MemberExpression[object.name=/^(${browserGlobals.join('|')})$/]`
  return {
    selector: `${member}[computed=false][property.name=/^(${properties})$/], ${member}[computed=true][property.value=/^(${properties})$/]`,
    message,
  }
}
const templateHTTP = templateProperty(
  'fetch|XMLHttpRequest',
  'Use the shared StuHelper HTTP client.',
)
const prefix =
  '/^(review_|resource_|community_|group_|reviews[.]|resources[.]|community[.]|groups[.])/'
const domain = {
  selector: `Literal[value=${prefix}], TemplateElement[value.cooked=${prefix}]`,
  message: 'Use moderation metadata and module-specific translations.',
}
export default [
  {
    files: [
      'apps/web/src/{features,shared}/**/*.vue',
      'frontend/*web*/**/*.vue',
      'frontend/**/web/**/*.vue',
    ],
    rules: { 'vue/no-restricted-html-elements': ['error', 'select', 'dialog'] },
  },
  {
    files: ['apps/**/*.vue', 'frontend/**/*.vue'],
    rules: { 'vue/no-restricted-syntax': ['error', templateHTTP] },
  },
  {
    files: ['apps/admin/src/features/moderation/**/*.vue'],
    rules: {
      'vue/no-restricted-syntax': [
        'error',
        domain,
        templateHTTP,
        templateProperty('open', 'Open attachments in AttachmentPreviewModal.'),
        {
          selector:
            'VElement[name="a"] > VStartTag > VAttribute[key.name="target"][value.value="_blank"]',
          message: 'Open attachments in AttachmentPreviewModal.',
        },
      ],
    },
  },
  { ignores: ['**/dist/**', '**/generated/**', 'apps/native/.dart_tool/**', 'apps/native/build/**'] },
  ...ts.configs.recommended,
  ...vue.configs['flat/essential'],
  { files: ['**/*.vue'], languageOptions: { parserOptions: { parser: ts.parser } } },
  { rules: { 'vue/multi-word-component-names': 'off' } },
  { files: ['**/wiki/**/*.vue', '**/Wiki*.vue'], rules: { 'vue/no-v-html': 'error' } },
  {
    files: ['apps/**/*.{ts,tsx,vue}', 'frontend/**/*.{ts,tsx,vue}'],
    rules: {
      'no-restricted-properties': ['error', ...restrictedHTTP],
      'no-restricted-globals': [
        'error',
        {
          name: 'fetch',
          message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of raw fetch.',
        },
        {
          name: 'XMLHttpRequest',
          message: 'Use @stuhelper/client-core and @stuhelper/vue-core instead of XMLHttpRequest.',
        },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: restrictedImports,
        },
      ],
    },
  },
  {
    files: ['apps/miniprogram/src/**/*.{ts,tsx,js}'],
    ignores: ['apps/miniprogram/src/runtime/files.ts'],
    rules: {
      'no-restricted-properties': [
        'error',
        ...restrictedHTTP,
        ...['request', 'uploadFile', 'downloadFile'].map((property) => ({
          object: 'wx', property, message: 'Use client-core or the native files bridge.',
        })),
      ],
      'no-restricted-syntax': ['error', {
        selector: 'MemberExpression[object.property.name="wx"][property.name=/^(request|uploadFile|downloadFile)$/]',
        message: 'Use client-core or the native files bridge.',
      }],
    },
  },
  {
    files: ['apps/admin/src/features/moderation/**/*.{ts,tsx,vue}'],
    rules: {
      'no-restricted-syntax': ['error', domain],
      'no-restricted-properties': [
        'error',
        ...restrictedHTTP,
        ...browserGlobals.map((object) => ({
          object,
          property: 'open',
          message: 'Open attachments in AttachmentPreviewModal.',
        })),
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: restrictedImports,
          patterns: [
            {
              group: ['**/academic/**', '**/resources/**', '**/community/**'],
              message: 'Use the injected moderation adapter.',
            },
          ],
        },
      ],
    },
  },
]
